package main

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"
)

// GET /v1/me shows a contributor what happened to their own data: how many receipts they have, how many carry weight in the public
// results, and for each recent receipt whether it counts and, if not, why. It needs the device key and returns nothing about anyone else.

type meReceipt struct {
	ID       string `json:"receipt_id"`
	When     string `json:"recorded"`
	Variant  string `json:"variant"`
	Task     string `json:"task_type"`
	Model    string `json:"model"`
	Imported bool   `json:"imported"`
	Self     string `json:"self_outcome"`
	Outcome  bool   `json:"has_outcome"`
	Counts   bool   `json:"counts"`
	Why      string `json:"why"`
	// NeedsOutcome is true for a live receipt that carries no weight only because no outcome has been reported (the page offers a one-click report).
	NeedsOutcome bool `json:"needs_outcome"`
	// Pending is a live receipt still waiting for anyone to report how it turned out; ReportSignals names what can be reported (ondorio_outcome).
	Pending       bool     `json:"pending"`
	ReportSignals []string `json:"report_signals,omitempty"`
}

// receiptWhy says whether a receipt carries weight in the results and, if not, what is missing. The order follows evaluate().
func receiptWhy(status, qreason, self, derived string, imported, clientOutcome, anyOutcome bool, devWeight float64) (bool, string) {
	switch {
	case status != "ok":
		return false, "set aside (" + qreason + "): it is kept but never counted"
	case derived == "ondorio":
		return true, "counts as a data point; following Ondorio's own advice is not independent evidence for the contributor minimum"
	case imported && !clientOutcome && self != "unknown":
		return true, "imported history counts as a self-report, the lowest weight, until git evidence confirms it: run `npx ondorio import --contribute`, which sends survival evidence for these"
	case self == "unknown" && !anyOutcome:
		return false, "self_outcome is unknown and no outcome was reported: send one with ondorio_outcome to give it weight"
	case devWeight < 1:
		return true, fmt.Sprintf("counts at reduced weight (%.0f%%): a new device ramps to full weight over %d days", devWeight*100, int(repRampDays))
	}
	return true, "counts"
}

func (s *Server) hMe(w http.ResponseWriter, r *http.Request) {
	dev, e := s.auth(bearer(r))
	if e != nil {
		writeErr(w, e)
		return
	}
	limit := 20
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = min(v, 100)
	}
	v, e := s.meView(dev, limit, r.URL.Query().Get("pending") == "1")
	if e != nil {
		writeErr(w, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}

// meView is what a device may see about its own data. pendingOnly lists just the live receipts still waiting for an outcome, so an agent
// that kept no receipt_ids can find them and report. Shared by GET /v1/me and the ondorio_me tool.
func (s *Server) meView(dev string, limit int, pendingOnly bool) (map[string]any, *apiErr) {
	st := s.st.deviceStats()[dev]
	weight, _ := repWeight(st, true, time.Now().Unix())
	var total, live, imported, quarantined, withOutcome int
	q := func(sql string, dst ...any) { s.st.db.QueryRow(sql, dev).Scan(dst...) }
	q(`SELECT COUNT(*), COALESCE(SUM(imported=0),0), COALESCE(SUM(imported=1),0), COALESCE(SUM(status<>'ok'),0) FROM receipt WHERE device_id=?`, &total, &live, &imported, &quarantined)
	q(`SELECT COUNT(DISTINCT o.receipt_id) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE r.device_id=?`, &withOutcome)
	rs, err := s.st.db.Query(`SELECT r.id, COALESCE(NULLIF(r.rcv,0),r.ts), r.variant, r.task_type, r.model, r.imported, r.self_outcome, r.status, r.qreason, r.derived,
		COALESCE((SELECT MAX(source='client') FROM outcome o WHERE o.receipt_id=r.id),0), (SELECT COUNT(*) FROM outcome o WHERE o.receipt_id=r.id)
		FROM receipt r WHERE r.device_id=? ORDER BY COALESCE(NULLIF(r.rcv,0),r.ts) DESC`, dev)
	if err != nil {
		return nil, &apiErr{Code: 500, Msg: "lookup failed"}
	}
	defer rs.Close()
	recent := []meReceipt{}
	counted, counting, waiting, reduced, pending := 0, 0, 0, 0, 0
	for rs.Next() {
		var m meReceipt
		var ts int64
		var imp, cl, n int
		var status, qr, derived string
		if rs.Scan(&m.ID, &ts, &m.Variant, &m.Task, &m.Model, &imp, &m.Self, &status, &qr, &derived, &cl, &n) != nil {
			continue
		}
		m.When, m.Imported, m.Outcome = time.Unix(ts, 0).UTC().Format("2006-01-02"), imp == 1, n > 0
		m.Counts, m.Why = receiptWhy(status, qr, m.Self, derived, m.Imported, cl == 1, n > 0, weight)
		m.NeedsOutcome = status == "ok" && !m.Counts && !m.Imported && m.Self == "unknown" && n == 0
		m.Pending = status == "ok" && !m.Imported && n == 0
		if m.Pending {
			pending++
			m.ReportSignals = outcomeSignals(m.Variant)
		}
		switch {
		case m.Counts:
			counting++
			if weight < 1 {
				reduced++
			}
		case status == "ok":
			waiting++
		}
		if len(recent) < limit && (!pendingOnly || m.Pending) { // the list shows the latest receipts; the summary counts all of them
			if m.Counts {
				counted++
			}
			recent = append(recent, m)
		}
	}
	return envelope("ondorio.me", map[string]any{
		"device_id":         dev,
		"registered":        time.Unix(st.Created, 0).UTC().Format("2006-01-02"),
		"weight":            r3(weight),
		"receipts":          map[string]any{"total": total, "live": live, "imported": imported, "set_aside": quarantined, "with_outcome": withOutcome},
		"summary":           map[string]any{"counting": counting, "waiting": waiting, "set_aside": quarantined, "reduced_weight": reduced, "full_weight_in_days": fullWeightDays(weight), "pending_outcome": pending},
		"recent":            recent,
		"recent_that_count": counted,
		"note":              "Answers show the number of reports behind every figure, from the first report. Your receipts count once they carry weight; this view shows only your own data.",
	}), nil
}

// outcomeSignals lists the outcome fields that apply to a variant.
func outcomeSignals(variant string) []string {
	if variant == variantGeneral {
		return []string{"accepted", "edited", "reused"}
	}
	return []string{"committed", "ci_passed", "pr_merged", "survived_7d", "rewritten"}
}

// cellProgress is a task type that has receipts but is still short of the contributor minimum.
type cellProgress struct {
	Variant, Task string
	Contributors  int
}

// closestCells lists the task types nearest to a published result, with their contributor counts (counts only, never per-model figures).
func (s *Store) cellProgress() []cellProgress {
	rs, err := s.db.Query(`SELECT r.variant, r.task_type,
		MIN(COUNT(DISTINCT COALESCE(NULLIF(r.repo_hash,''), r.device_id)), COUNT(DISTINCT r.device_id)) AS n
		FROM receipt r WHERE r.status='ok' GROUP BY r.variant, r.task_type ORDER BY n DESC, COUNT(*) DESC LIMIT 200`)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var out []cellProgress
	for rs.Next() {
		var c cellProgress
		rs.Scan(&c.Variant, &c.Task, &c.Contributors)
		out = append(out, c)
	}
	return out
}

// fullWeightDays is how many days remain until a device reaches full weight (0 when it already has).
func fullWeightDays(w float64) int {
	if w >= 1 {
		return 0
	}
	return int(math.Ceil((1 - w) * repRampDays / (1 - repNewDevice)))
}
