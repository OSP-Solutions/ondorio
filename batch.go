package main

import (
	"io"
	"net/http"
	"time"
)

// POST /v1/receipts/batch: bulk upload of imported history (receipts whose occurred_at is more than 6 hours old), with an
// optional client outcome per item. One request replaces up to 50 receipt+outcome round trips, so a user with hundreds of past
// sessions can publish them in seconds. The rules are unchanged: every card is validated like POST /v1/receipts, the imported caps
// (dailyImported/day and burstImported/hour per device) apply, duplicates are still quarantined (each stored result says how it was treated), and cards
// that do not fit the budget are DEFERRED (not stored, not quarantined) so the client can retry them later.

const batchMax = 50

type batchItem struct {
	Card    Card        `json:"card"`
	Outcome *OutcomeReq `json:"outcome"`
}

type batchReq struct {
	Items []batchItem `json:"items"`
}

// backdated reports whether a card describes work from more than 6 hours ago (imported history).
func backdated(c *Card, now time.Time) bool {
	if c.OccurredAt == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, c.OccurredAt)
	return err == nil && now.Sub(t) > 6*time.Hour
}

func (s *Server) hBatch(w http.ResponseWriter, r *http.Request) {
	anon := bearer(r) == ""
	var dev string
	if !anon {
		var e *apiErr
		if dev, e = s.auth(bearer(r)); e != nil {
			writeErr(w, e)
			return
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		writeErr(w, bad("body too large or unreadable (max 256 KB)"))
		return
	}
	var req batchReq
	if e := strictJSON(body, &req); e != nil {
		writeErr(w, e)
		return
	}
	if len(req.Items) == 0 || len(req.Items) > batchMax {
		writeErr(w, bad("items must hold 1 to %d entries", batchMax))
		return
	}
	now := time.Now()
	results := make([]map[string]any, 0, len(req.Items))
	stored, deferred := 0, 0
	for i := range req.Items {
		it := &req.Items[i]
		if !backdated(&it.Card, now) {
			results = append(results, map[string]any{"status": "rejected", "error": "batch accepts imported history only: occurred_at must be more than 6 hours ago (use POST /v1/receipts for live receipts)"})
			continue
		}
		if anon { // keyless import: each card gets its own one-off identity and token; the imported budget is per address and per day
			id, tok, e := s.anonReceipt(r, &it.Card)
			if e != nil {
				if e.Code == 429 {
					deferred++
					results = append(results, map[string]any{"status": "deferred", "retry_after_s": max(e.RetryAfter, 3600), "reason": e.Msg})
				} else {
					results = append(results, map[string]any{"status": "rejected", "error": e.Msg})
				}
				continue
			}
			stored++
			res := map[string]any{"status": "stored", "receipt_id": id, "receipt_token": tok, "treatment": it.Card.treatment}
			if it.Outcome != nil {
				it.Outcome.ReceiptID = id
				if odev, oe := s.outcomeDev("", tok, id); oe == nil {
					if _, oe := s.doOutcome(odev, it.Outcome); oe != nil {
						res["outcome"] = "rejected: " + oe.Msg
					} else {
						res["outcome"] = "ok"
						if len(it.Outcome.droppedTags) > 0 {
							res["outcome_dropped_tags"] = it.Outcome.droppedTags
						}
					}
				}
			}
			results = append(results, res)
			continue
		}
		if s.st.countSinceKind(dev, now.Add(-time.Hour).Unix(), 1) >= burstImported {
			deferred++
			results = append(results, map[string]any{"status": "deferred", "retry_after_s": 3600, "reason": "hourly import budget used"})
			continue
		}
		id, e := s.doReceipt(dev, &it.Card)
		if e != nil {
			if e.Code == 429 {
				deferred++
				results = append(results, map[string]any{"status": "deferred", "retry_after_s": 6 * 3600, "reason": e.Msg})
			} else {
				results = append(results, map[string]any{"status": "rejected", "error": e.Msg})
			}
			continue
		}
		stored++
		res := map[string]any{"status": "stored", "receipt_id": id, "treatment": it.Card.treatment}
		if it.Outcome != nil {
			it.Outcome.ReceiptID = id
			if _, oe := s.doOutcome(dev, it.Outcome); oe != nil {
				res["outcome"] = "rejected: " + oe.Msg
			} else {
				res["outcome"] = "ok"
				if len(it.Outcome.droppedTags) > 0 {
					res["outcome_dropped_tags"] = it.Outcome.droppedTags
				}
			}
		}
		results = append(results, res)
	}
	writeJSON(w, 200, envelope("ondorio.receipts_batch", map[string]any{"results": results, "stored": stored, "deferred": deferred}))
}
