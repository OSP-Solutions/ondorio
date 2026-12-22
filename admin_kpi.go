package main

import (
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
	return map[string]any{"by_variant": rows, "total": total, "over_7d": old}
}

// feedback reports how the everyday-work feedback links perform: links handed out, links answered, and what people said.
func (s *Server) feedback(since int64) map[string]any {
	ttl := int64(feedbackTTL / time.Second)
	issued := s.scalar(`SELECT COUNT(*) FROM feedback_link WHERE exp - ? >= ?`, ttl, since)
	answered := s.scalar(`SELECT COUNT(*) FROM feedback_link WHERE exp - ? >= ? AND uses > 0`, ttl, since)
	rows := s.qrows(`SELECT COALESCE(SUM(accepted=1),0) AS useful, COALESCE(SUM(accepted=0),0) AS not_useful, ROUND(AVG(edited),2) AS avg_edited FROM outcome WHERE source='human' AND ts >= ?`, since)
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
	out := []map[string]any{}
	for _, c := range []string{"none", "single_report", "low", "medium", "high"} {
		out = append(out, map[string]any{"confidence": c, "answers": got[c]})
	}
	return out
}

var _ = sort.Strings
