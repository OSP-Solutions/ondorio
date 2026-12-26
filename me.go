package main

import (
	"encoding/json"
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
	OverCap  bool   `json:"over_cap,omitempty"` // has weight of its own, but newer reports already fill the per-contributor limit
	// NeedsOutcome is true for a live receipt that carries no weight only because no outcome has been reported (the page offers a one-click report).
	NeedsOutcome bool `json:"needs_outcome"`
	// Pending is a live receipt still waiting for anyone to report how it turned out; ReportSignals names what can be reported (ondorio_outcome).
	Pending       bool     `json:"pending"`
	ReportSignals []string `json:"report_signals,omitempty"`
	// Signals are the outcome signals as they stand, each with who sent it and when; Status is why a check has, or lacks, a result.
	Signals []meSignal `json:"signals,omitempty"`
	Status  []meSignal `json:"status,omitempty"`
}

type meSignal struct {
	Signal string `json:"signal"`
	Value  any    `json:"value"`
	Source string `json:"source"` // client, agent, rating_link or late_rating_link
	Date   string `json:"date"`
}

var sourceNames = map[string]string{"human": "rating_link", "late": "late_rating_link"}

// signalsOf reads one of the device's own receipts' current signals and status fields.
func (s *Server) signalsOf(id string) (signals, status []meSignal) {
	day := func(ts int64) string { return time.Unix(ts, 0).UTC().Format("2006-01-02") }
	if sig, err := rankSignals(s.st.db, id); err == nil {
		for i, x := range sig {
			if x.val == nil {
				continue
			}
			var v any = x.val
			if n, ok := x.val.(int64); ok && outcomeCols[i] != "rewritten" && outcomeCols[i] != "edited" {
				v = n == 1
			}
			signals = append(signals, meSignal{outcomeCols[i], v, firstNonEmpty(sourceNames[x.source], x.source), day(x.ts)})
		}
	}
	rs, err := s.st.db.Query(`SELECT field, value, source, ts FROM outcome_status WHERE receipt_id=? ORDER BY field, source`, id)
	if err != nil {
		return signals, nil
	}
	defer rs.Close()
	for rs.Next() {
		var m meSignal
		var raw string
		var ts int64
		if rs.Scan(&m.Signal, &raw, &m.Source, &ts) == nil {
			m.Value, m.Date = json.RawMessage(raw), day(ts)
			status = append(status, m)
		}
	}
	return signals, status
}

// What a stored receipt adds to its whole task-type figure, the broadest one public answers show for it.
const (
	tallyOK      = iota // adds weight
	tallyNoScore        // no evidence of success or failure
	tallyOverCap        // newer reports from this device already fill contribCap for that model
)

// tallyState says which of this device's receipts add nothing, using the same scoring, weighting and cap as aggregateWith.
// Narrower matches (a subtype, stack or period) hold fewer reports, so a receipt over the limit here can still count there.
func (s *Server) tallyState(dev string, devWeight float64) (out map[string]int, before, after float64, err error) {
	rs, err := s.st.db.Query(`SELECT DISTINCT variant, task_type FROM receipt WHERE device_id=? AND status='ok'`, dev)
	if err != nil {
		return nil, 0, 0, err
	}
	var cells []filter
	for rs.Next() {
		f := filter{device: dev}
		if rs.Scan(&f.variant, &f.task) == nil {
			cells = append(cells, f)
		}
	}
	rs.Close()
	now := time.Now().Unix()
	out = map[string]int{}
	for _, f := range cells {
		rows, err := s.st.rows(f) // newest first, the order the cap is filled in
		if err != nil {
			return nil, 0, 0, err
		}
		used := map[string]float64{}
		for i := range rows {
			r := &rows[i]
			_, w, _ := evaluate(r)
			if w == 0 {
				out[r.id] = tallyNoScore
				continue
			}
			w *= devWeight
			if r.ts > 0 {
				w *= decay(math.Max(0, float64(now-r.ts)/86400), halfLifeDays)
			}
			k := canonModel(r.model) // all rows are this device's, so the per-device cap is the one that binds
			before += w
			room := contribCap - used[k]
			if room < 1e-9 {
				out[r.id] = tallyOverCap
				continue
			}
			used[k] += math.Min(w, room)
			after += math.Min(w, room)
		}
	}
	return out, before, after, nil
}

// receiptWhy says whether a receipt carries weight in the results and, if not, what is missing. The order follows evaluate().
func receiptWhy(status, qreason, self, derived string, imported, clientOutcome, anyOutcome bool, tally int, devWeight float64, down bool) (bool, string) {
	switch {
	case status != "ok":
		return false, "set aside (" + qreason + "): it is kept but never counted"
	case tally == tallyNoScore && !anyOutcome:
		return false, "self_outcome is unknown and no outcome was reported: send one with ondorio_outcome to give it weight"
	case tally == tallyNoScore:
		return false, "self_outcome is unknown and the reported signals do not decide success or failure, so it carries no weight"
	case tally == tallyOverCap:
		return false, fmt.Sprintf("adds no weight to the whole task-type figure for this model: newer reports from this device already fill the %.1f limit. It is still in the report count, and can count in narrower matches", contribCap)
	case derived == "ondorio":
		return true, "counts as a data point; following Ondorio's own advice is not independent evidence for the contributor minimum"
	case imported && !clientOutcome && self != "unknown":
		return true, "imported history counts as a self-report, the lowest weight, until git evidence confirms it: run `npx ondorio import --contribute`, which sends survival evidence for these"
	case down:
		why := fmt.Sprintf("counts at reduced weight (%.0f%%): more than %.0f%% of the receipts this device sent in the last %d days were set aside, so it also does not count as an independent contributor until that share drops", devWeight*100, badShare*100, int(badWindow.Hours()/24))
		if devWeight < repBadFactor {
			why += fmt.Sprintf("; it is also a new device, which ramps over %d days", int(repRampDays))
		}
		return true, why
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
	st := s.st.deviceStats(time.Now().Add(-badWindow).Unix())[dev]
	weight, _ := repWeight(st, true, time.Now().Unix())
	down := markedDown(st)
	var fullIn any = fullWeightDays(weight)
	if down {
		fullIn = nil // it depends on what is set aside from now on, so no date can be given
	}
	var total, live, imported, quarantined, withOutcome int
	q := func(sql string, dst ...any) { s.st.db.QueryRow(sql, dev).Scan(dst...) }
	q(`SELECT COUNT(*), COALESCE(SUM(imported=0),0), COALESCE(SUM(imported=1),0), COALESCE(SUM(status<>'ok'),0) FROM receipt WHERE device_id=?`, &total, &live, &imported, &quarantined)
	q(`SELECT COUNT(DISTINCT o.receipt_id) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE r.device_id=?`, &withOutcome)
	tally, before, after, err := s.tallyState(dev, weight) // before the query below: it reads from the database too
	if err != nil {
		return nil, &apiErr{Code: 500, Msg: "lookup failed"}
	}
	rs, err := s.st.db.Query(`SELECT r.id, COALESCE(NULLIF(r.rcv,0),r.ts), r.variant, r.task_type, r.model, r.imported, r.self_outcome, r.status, r.qreason, r.derived,
		COALESCE((SELECT MAX(source='client') FROM outcome o WHERE o.receipt_id=r.id),0), (SELECT COUNT(*) FROM outcome o WHERE o.receipt_id=r.id)
		FROM receipt r WHERE r.device_id=? ORDER BY COALESCE(NULLIF(r.rcv,0),r.ts) DESC`, dev)
	if err != nil {
		return nil, &apiErr{Code: 500, Msg: "lookup failed"}
	}
	defer rs.Close()
	recent := []meReceipt{}
	counted, counting, waiting, reduced, pending, overCap := 0, 0, 0, 0, 0, 0
	for rs.Next() {
		var m meReceipt
		var ts int64
		var imp, cl, n int
		var status, qr, derived string
		if rs.Scan(&m.ID, &ts, &m.Variant, &m.Task, &m.Model, &imp, &m.Self, &status, &qr, &derived, &cl, &n) != nil {
			continue
		}
		m.When, m.Imported, m.Outcome = time.Unix(ts, 0).UTC().Format("2006-01-02"), imp == 1, n > 0
		m.Counts, m.Why = receiptWhy(status, qr, m.Self, derived, m.Imported, cl == 1, n > 0, tally[m.ID], weight, down)
		m.OverCap = status == "ok" && tally[m.ID] == tallyOverCap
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
		case m.OverCap:
			overCap++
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
	rs.Close() // the lookups below need the connection
	for i := range recent {
		recent[i].Signals, recent[i].Status = s.signalsOf(recent[i].ID)
	}
	return envelope("ondorio.me", map[string]any{
		"device_id":  dev,
		"registered": time.Unix(st.Created, 0).UTC().Format("2006-01-02"),
		"weight":     r3(weight),
		"receipts":   map[string]any{"total": total, "live": live, "imported": imported, "set_aside": quarantined, "with_outcome": withOutcome},
		"summary": map[string]any{"counting": counting, "waiting": waiting, "set_aside": quarantined, "reduced_weight": reduced, "full_weight_in_days": fullIn, "marked_down": down, "pending_outcome": pending, "over_cap": overCap,
			// what this key's receipts would add to the whole task-type figures without the per-contributor limit, and what they do add
			"weight_before_cap": r3(before), "weight_after_cap": r3(after)},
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
		` + contributorsSQL + ` AS n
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
