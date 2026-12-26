package main

import (
	"database/sql"
	"sort"
	"strings"
	"time"
)

// KPI sections of the admin product report: growth (who joins and stays), the outcome backlog, human feedback, publication coverage,
// and a timeline whose bucket size follows the range (5 minutes for the last hour, hours for a day, days beyond).

// bucketFor picks the timeline bucket in seconds for a range of the given length (0 = all time).
func bucketFor(secs int64) (int64, string) {
	switch {
	case secs > 0 && secs <= 3600:
		return 300, "5 minutes"
	case secs > 0 && secs <= 86400:
		return 3600, "hour"
	}
	return 86400, "day"
}

func bucketLabel(ts, size int64) string {
	layout := "2006-01-02T15:04"
	if size >= 86400 {
		layout = "2006-01-02T00:00"
	}
	return time.Unix(ts, 0).UTC().Format(layout)
}

// timeline returns receipts per bucket and mode, newest last, with bucket start times as ISO strings.
func (s *Server) timeline(ok1 string, args []any, size int64) []map[string]any {
	rows := s.qrows(`SELECT (r.ts/?)*? AS b, r.variant AS variant, COUNT(*) AS receipts FROM receipt r WHERE `+ok1+` GROUP BY 1,2 ORDER BY 1`, append([]any{size, size}, args...)...)
	for _, r := range rows {
		if b, ok := r["b"].(int64); ok {
			r["t"] = bucketLabel(b, size)
		}
		delete(r, "b")
	}
	return rows
}

func (s *Server) scalar(q string, args ...any) int64 {
	var n int64
	s.st.db.QueryRow(q, args...).Scan(&n)
	return n
}

// growth answers: are people joining, sending a first receipt, and coming back? Live receipts only (imported history is not engagement).
func (s *Server) growth(since, size int64) map[string]any {
	now := time.Now().Unix()
	live := "r.status='ok' AND r.imported=0"
	active := func(d int64) int64 {
		return s.scalar(`SELECT COUNT(DISTINCT r.device_id) FROM receipt r WHERE `+live+` AND r.device_id NOT LIKE 'an\_%' ESCAPE '\' AND COALESCE(NULLIF(r.rcv,0),r.ts) >= ?`, now-d*86400)
	}
	newDev := s.scalar(`SELECT COUNT(*) FROM device WHERE kind<>'anon' AND created >= ?`, since)
	activated := s.scalar(`SELECT COUNT(*) FROM device d WHERE d.kind<>'anon' AND d.created >= ? AND EXISTS(SELECT 1 FROM receipt r WHERE r.device_id=d.id AND `+live+`)`, since)
	returning := s.scalar(`SELECT COUNT(*) FROM (SELECT r.device_id FROM receipt r WHERE ` + live + ` GROUP BY r.device_id HAVING COUNT(DISTINCT date(r.ts,'unixepoch'))>=2)`)
	everSent := s.scalar(`SELECT COUNT(DISTINCT r.device_id) FROM receipt r WHERE r.device_id NOT LIKE 'an\_%' ESCAPE '\' AND ` + live)
	var mins []float64
	for _, r := range s.qrows(`SELECT d.created AS c, MIN(COALESCE(NULLIF(r.rcv,0),r.ts)) AS f FROM device d JOIN receipt r ON r.device_id=d.id AND `+live+` WHERE d.kind<>'anon' AND d.created >= ? GROUP BY d.id`, since) {
		c, f := r["c"].(int64), r["f"].(int64)
		if f >= c {
			mins = append(mins, float64(f-c)/60)
		}
	}
	var ttfr any
	if len(mins) > 0 {
		ttfr = int64(median(mins))
	}
	series := s.qrows(`SELECT (created/?)*? AS b, COUNT(*) AS devices FROM device WHERE kind<>'anon' AND created >= ? GROUP BY 1 ORDER BY 1`, size, size, since)
	for _, r := range series {
		if b, ok := r["b"].(int64); ok {
			r["t"] = bucketLabel(b, size)
		}
		delete(r, "b")
	}
	return map[string]any{
		"new_devices": newDev, "activated": activated, "returning": returning, "ever_sent": everSent,
		"dau": active(1), "wau": active(7), "mau": active(30), "time_to_first_receipt_min_p50": ttfr, "new_devices_series": series,
	}
}

// backlog is live receipts still waiting for any outcome, by age: the pile the settle step has to work through.
func (s *Server) backlog() map[string]any {
	now := time.Now().Unix()
	rows := s.qrows(`SELECT r.variant AS variant, COUNT(*) AS total,
		SUM(? - COALESCE(NULLIF(r.rcv,0),r.ts) < 86400) AS under_1d,
		SUM(? - COALESCE(NULLIF(r.rcv,0),r.ts) >= 86400 AND ? - COALESCE(NULLIF(r.rcv,0),r.ts) < 604800) AS d1_7,
		SUM(? - COALESCE(NULLIF(r.rcv,0),r.ts) >= 604800) AS over_7d
		FROM receipt r LEFT JOIN receipt_latest l ON l.receipt_id=r.id
		WHERE r.status='ok' AND r.imported=0 AND l.receipt_id IS NULL GROUP BY r.variant`, now, now, now, now)
	var total, old int64
	for _, r := range rows {
		if n, ok := r["total"].(int64); ok {
			total += n
		}
		if n, ok := r["over_7d"].(int64); ok {
			old += n
		}
	}
	// the alarm for checks that stopped running: git saw the commit over two weeks ago and no survival result has arrived
	overdue := s.scalar(`SELECT COUNT(*) FROM receipt r JOIN receipt_latest l ON l.receipt_id=r.id WHERE r.status='ok' AND r.imported=0 AND r.variant='code'
		AND l.committed=1 AND COALESCE(l.by_client,0)&1<>0 AND l.survived_7d IS NULL AND COALESCE(NULLIF(r.rcv,0),r.ts) < ?`, now-14*86400)
	return map[string]any{"by_variant": rows, "total": total, "over_7d": old, "checks_overdue": overdue}
}

// feedback reports how the everyday-work feedback links perform: links handed out, links answered, and what people said.
func (s *Server) feedback(since int64) map[string]any {
	ttl := int64(feedbackTTL / time.Second)
	issued := s.scalar(`SELECT COUNT(*) FROM feedback_link WHERE exp - ? >= ?`, ttl, since)
	answered := s.scalar(`SELECT COUNT(*) FROM feedback_link WHERE exp - ? >= ? AND uses > 0`, ttl, since)
	rows := s.qrows(`SELECT COALESCE(SUM(accepted=1),0) AS useful, COALESCE(SUM(accepted=0),0) AS not_useful, ROUND(AVG(edited),2) AS avg_edited FROM outcome WHERE source IN ('human','late') AND ts >= ?`, since)
	out := map[string]any{"issued": issued, "answered": answered}
	if len(rows) > 0 {
		for k, v := range rows[0] {
			out[k] = v
		}
	}
	return out
}

// published counts what the public site shows: task and subtype pages with a real result, and task/stack pairs with enough contributors.
func (s *Server) published() map[string]any {
	tasks, subs := s.publishedCells()
	return map[string]any{"task_pages": len(tasks), "subtype_pages": len(subs), "stack_pairs": len(s.st.combos(s.cfg.IndexMinN))}
}

// answerConfidence extracts the confidence of a preflight answer (none, low, medium or high); "" for anything else.
func answerConfidence(v any) string {
	m, _ := v.(map[string]any)
	c, _ := m["confidence"].(string)
	switch c {
	case "none", "single_report", "low", "medium", "high":
		return c
	}
	return ""
}

// noteAnswer counts a served preflight answer by confidence. Only the four fixed names are ever stored.
func (r *Recorder) noteAnswer(v any) {
	if c := answerConfidence(v); c != "" {
		r.countMCP("mcp:answer:"+c, "2xx")
	}
	if m, _ := v.(map[string]any); m != nil {
		if model, _ := m["recommended"].(string); model != "" {
			r.countMCP("mcp:recommended", "2xx") // that one was given, not which
		}
	}
}

// answerQuality is how many preflight answers had data (low to high) versus none, in the window. This is the product's core promise.
func (s *Server) answerQuality(w window) []map[string]any {
	h0, h1 := w.start/60, (w.end+59)/60
	got := map[string]int64{}
	rs, err := s.st.db.Query(`SELECT path, SUM(requests) FROM tr_path WHERE hour >= ? AND hour < ? AND path LIKE 'mcp:answer:%' GROUP BY path`, h0, h1)
	if err == nil {
		for rs.Next() {
			var p string
			var n int64
			if rs.Scan(&p, &n) == nil {
				got[strings.TrimPrefix(p, "mcp:answer:")] += n
			}
		}
		rs.Close()
	}
	var recommended int64
	s.st.db.QueryRow(`SELECT COALESCE(SUM(requests),0) FROM tr_path WHERE hour >= ? AND hour < ? AND path = 'mcp:recommended'`, h0, h1).Scan(&recommended)
	out := []map[string]any{{"confidence": "recommended", "answers": recommended}}
	for _, c := range []string{"none", "single_report", "low", "medium", "high"} {
		out = append(out, map[string]any{"confidence": c, "answers": got[c]})
	}
	return out
}

// verifiedWeekly is the north-star measure: reports that got a git-checked outcome, by the week it arrived, and the device keys
// behind them. Keyless cards count as reports but not as senders.
func (s *Server) verifiedWeekly(since int64) []map[string]any {
	return s.qrows(`SELECT date(o.ts,'unixepoch','-6 days','weekday 1') AS week, COUNT(DISTINCT o.receipt_id) AS reports,
		COUNT(DISTINCT CASE WHEN r.device_id NOT LIKE 'an\_%' ESCAPE '\' THEN r.device_id END) AS keyed_senders
		FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE o.source='client' AND r.status='ok' AND o.ts >= ? GROUP BY 1 ORDER BY 1 DESC`, since)
}

// integrity compares, per tool, what agents said with what git showed, and how often anything was reported at all, so that staying
// silent is visible. coverage is over the reports that could be checked: live coding work at least a day old.
func (s *Server) integrity(where string, args []any) map[string]any {
	rs, err := s.st.db.Query(`SELECT r.harness, r.self_outcome, r.variant, r.imported, COALESCE(NULLIF(r.rcv,0),r.ts), l.committed, l.ci_passed, l.pr_merged, l.survived_7d, l.rewritten,
		COALESCE(l.by_client,0), EXISTS(SELECT 1 FROM outcome o WHERE o.receipt_id=r.id) FROM receipt r LEFT JOIN receipt_latest l ON l.receipt_id=r.id WHERE `+where, args...)
	if err != nil {
		return nil
	}
	defer rs.Close()
	type tool struct{ receipts, reported, checked, saidSuccess, saidFail int }
	tools := map[string]*tool{}
	eligible, covered, dayAgo := 0, 0, time.Now().Unix()-86400
	for rs.Next() {
		var harness, self, variant string
		var imported, reported bool
		var rcv int64
		var c, ci, pr, surv sql.NullInt64
		var rw sql.NullFloat64
		var byClient uint8
		if rs.Scan(&harness, &self, &variant, &imported, &rcv, &c, &ci, &pr, &surv, &rw, &byClient, &reported) != nil {
			continue
		}
		t := tools[harness]
		if t == nil {
			t = &tool{}
			tools[harness] = t
		}
		t.receipts++
		if reported {
			t.reported++
		}
		if variant == variantCode && !imported && rcv <= dayAgo {
			eligible++
			if byClient != 0 {
				covered++
			}
		}
		if byClient == 0 {
			continue
		}
		t.checked++
		row := recRow{committed: nbool(c), ci: nbool(ci), pr: nbool(pr), surv: nbool(surv)}
		if rw.Valid {
			row.rewritten = &rw.Float64
		}
		ok, decided := verdict(row.only(byClient))
		switch {
		case !decided:
		case self == "success" && !ok:
			t.saidSuccess++
		case self == "fail" && ok:
			t.saidFail++
		}
	}
	rows := []map[string]any{}
	for _, name := range keysOf(tools) {
		t := tools[name]
		rows = append(rows, map[string]any{"harness": name, "receipts": t.receipts, "with_outcome": t.reported, "git_checked": t.checked, "said_success_git_failed": t.saidSuccess, "said_fail_git_succeeded": t.saidFail})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i]["receipts"].(int) > rows[j]["receipts"].(int) })
	return map[string]any{"by_harness": rows[:min(len(rows), 30)], "eligible": eligible, "git_checked": covered}
}

// declared tallies the optional fields senders add, and the status fields of outcomes. Fixed vocabularies and short version labels only.
func (s *Server) declared(where string, args []any) []map[string]any {
	q := `SELECT j.key AS field, CAST(j.value AS TEXT) AS value, COUNT(*) AS receipts FROM receipt r, json_each(NULLIF(r.extra,'')) j
		WHERE ` + where + ` AND j.key NOT IN ('approvals_by','tokens_cache_write','human_stops','permission_granted') GROUP BY 1,2
		UNION ALL SELECT o.field, TRIM(o.value,'"'), COUNT(*) FROM outcome_status o JOIN receipt r ON r.id=o.receipt_id
		WHERE ` + where + ` AND o.field IN ('ci_status','ci_reason','match','survival_method','closed_reason','changed_later') GROUP BY 1,2
		ORDER BY 1, 3 DESC LIMIT 300`
	return s.qrows(q, append(append([]any{}, args...), args...)...)
}

// sentFigures summarises the figures that are stored with a card and shown nowhere else.
func (s *Server) sentFigures(where string, args []any) []map[string]any {
	return s.qrows(`SELECT COUNT(*) AS receipts, COALESCE(SUM(r.requested_model<>'' AND r.requested_model<>r.model),0) AS other_model_asked,
		COUNT(r.approvals) AS with_approvals, ROUND(AVG(r.approvals),1) AS avg_approvals, COUNT(r.wait_s) AS with_wait, CAST(AVG(r.wait_s) AS INTEGER) AS avg_wait_s,
		COALESCE(SUM(r.prompted_by='report_link'),0) AS from_report_link, COALESCE(SUM(r.retry_of<>''),0) AS retries,
		ROUND(100.0*SUM(r.retry_of<>'' AND r.self_outcome='success')/NULLIF(SUM(r.retry_of<>'' AND r.self_outcome<>'unknown'),0)) AS retry_success_pct,
		ROUND(100.0*SUM(r.retry_of='' AND r.self_outcome='success')/NULLIF(SUM(r.retry_of='' AND r.self_outcome<>'unknown'),0)) AS other_success_pct,
		ROUND(AVG(json_extract(NULLIF(r.extra,''),'$.human_stops')),1) AS avg_human_stops,
		SUM(json_extract(NULLIF(r.extra,''),'$.approvals_by.permission')) AS approvals_permission,
		SUM(json_extract(NULLIF(r.extra,''),'$.approvals_by.clarification')) AS approvals_clarification,
		SUM(json_extract(NULLIF(r.extra,''),'$.approvals_by.correction')) AS approvals_correction
		FROM receipt r WHERE `+where, args...)
}

// otherShare is, per week and model, how much of the work fell into an "other" class: a rise means the classes no longer fit.
func (s *Server) otherShare(where string, args []any) []map[string]any {
	return s.qrows(`SELECT date(r.ts,'unixepoch','-6 days','weekday 1') AS week, r.model AS model, COUNT(*) AS receipts,
		SUM(r.task_type='other' OR r.subtype='other') AS other, ROUND(100.0*SUM(r.task_type='other' OR r.subtype='other')/COUNT(*)) AS other_pct
		FROM receipt r WHERE `+where+` GROUP BY 1,2 ORDER BY 1 DESC, 3 DESC, 2 LIMIT 100`, args...)
}

// Thresholds of the burst report: how many in one hour is worth a look.
const (
	burstKeys    = 3
	burstKeyless = 10
)

// bursts lists hours with many new device keys, and hours with many keyless cards for one model: the two cheap ways to look like
// several independent senders. Counts by hour only; no address is stored anywhere.
func (s *Server) bursts(since int64) map[string]any {
	return map[string]any{
		"registrations": s.qrows(`SELECT strftime('%Y-%m-%d %H:00', d.created, 'unixepoch') AS hour, COUNT(*) AS keys,
			SUM(EXISTS(SELECT 1 FROM receipt r WHERE r.device_id=d.id AND COALESCE(NULLIF(r.rcv,0),r.ts)-d.created < 60)) AS sent_within_a_minute,
			SUM(NOT EXISTS(SELECT 1 FROM receipt r WHERE r.device_id=d.id)) AS never_sent
			FROM device d WHERE d.kind<>'anon' AND d.created >= ? GROUP BY 1 HAVING COUNT(*) >= ? ORDER BY 1 DESC LIMIT 50`, since, burstKeys),
		"keyless": s.qrows(`SELECT strftime('%Y-%m-%d %H:00', r.rcv, 'unixepoch') AS hour, r.model AS model, COUNT(*) AS cards, COUNT(DISTINCT r.task_type) AS task_types,
			SUM(r.status<>'ok') AS set_aside FROM receipt r WHERE r.imported=0 AND r.device_id LIKE 'an\_%' ESCAPE '\' AND r.rcv >= ?
			GROUP BY 1,2 HAVING COUNT(*) >= ? ORDER BY 1 DESC LIMIT 50`, since, burstKeyless),
	}
}
