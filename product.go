package main

import (
	"net/http"
	"net/url"
	"time"
)

// Admin product report: what contributors actually send (classes, models, stacks, context, outcomes) and
// what is published. Reads the same tables as the public aggregates but includes everything, below the
// publication threshold and quarantined, because it is only reachable with the admin token.

var productRanges = map[string]int64{"1h": 3600, "6h": 6 * 3600, "24h": 86400, "7d": 7 * 86400, "30d": 30 * 86400, "90d": 90 * 86400, "all": 0}

// qrows runs a query and returns each row as a column->value map (numbers stay numbers, NULL becomes nil).
func (s *Server) qrows(q string, args ...any) []map[string]any {
	out := []map[string]any{}
	rs, err := s.st.db.Query(q, args...)
	if err != nil {
		return out
	}
	defer rs.Close()
	cols, _ := rs.Columns()
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if rs.Scan(ptrs...) != nil {
			continue
		}
		row := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			row[c] = vals[i]
		}
		out = append(out, row)
	}
	return out
}

func (s *Server) buildProduct(q url.Values) map[string]any {
	rng := q.Get("range")
	secs, ok := productRanges[rng]
	if !ok {
		rng, secs = "30d", productRanges["30d"]
	}
	since := int64(0)
	if secs > 0 {
		since = time.Now().Unix() - secs
	}
	variant := normVariant(q.Get("variant"))
	if variant != variantCode && variant != variantGeneral {
		variant = ""
	}
	// every query shares this filter; r is the receipt table alias
	where := "r.ts >= ? AND (? = '' OR r.variant = ?)"
	args := []any{since, variant, variant}
	ok1 := where + " AND r.status = 'ok'"

	one := func(query string, a ...any) any {
		rows := s.qrows(query, a...)
		if len(rows) == 0 {
			return nil
		}
		for _, v := range rows[0] {
			return v
		}
		return nil
	}
	rep := map[string]any{"range": rng, "variant": variant, "min_n": s.cfg.MinN, "index_min_n": s.cfg.IndexMinN}
	rep["totals"] = map[string]any{
		"receipts":              one("SELECT COUNT(*) FROM receipt r WHERE "+where, args...),
		"accepted":              one("SELECT COUNT(*) FROM receipt r WHERE "+ok1, args...),
		"quarantined":           one("SELECT COUNT(*) FROM receipt r WHERE "+where+" AND r.status <> 'ok'", args...),
		"devices":               one("SELECT COUNT(DISTINCT r.device_id) FROM receipt r WHERE "+where, args...),
		"outcomes":              one("SELECT COUNT(*) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE "+where, args...),
		"receipts_with_outcome": one("SELECT COUNT(DISTINCT o.receipt_id) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE "+where, args...),
		"new_devices":           one("SELECT COUNT(*) FROM device WHERE kind<>'anon' AND created >= ?", since),
		"all_devices":           one("SELECT COUNT(*) FROM device WHERE kind<>'anon'"),
		"imported":              one("SELECT COUNT(*) FROM receipt r WHERE "+ok1+" AND r.imported=1", args...),
		"imported_all":          one("SELECT COUNT(*) FROM receipt WHERE status='ok' AND imported=1"),
		"unknown_outcome":       one("SELECT COUNT(*) FROM receipt r WHERE "+ok1+" AND r.self_outcome='unknown'", args...),
		"first_receipt_ts":      one("SELECT MIN(ts) FROM receipt WHERE status='ok'"),
	}
	if secs > 0 { // the same counts for the period of equal length just before, so the admin can show change versus the previous period
		prevSince := since - secs
		pw := "r.ts >= ? AND r.ts < ? AND (? = '' OR r.variant = ?)"
		pa := []any{prevSince, since, variant, variant}
		rep["previous"] = map[string]any{
			"accepted":              one("SELECT COUNT(*) FROM receipt r WHERE "+pw+" AND r.status = 'ok'", pa...),
			"quarantined":           one("SELECT COUNT(*) FROM receipt r WHERE "+pw+" AND r.status <> 'ok'", pa...),
			"devices":               one("SELECT COUNT(DISTINCT r.device_id) FROM receipt r WHERE "+pw, pa...),
			"receipts":              one("SELECT COUNT(*) FROM receipt r WHERE "+pw, pa...),
			"receipts_with_outcome": one("SELECT COUNT(DISTINCT o.receipt_id) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE "+pw, pa...),
			"new_devices":           one("SELECT COUNT(*) FROM device WHERE kind<>'anon' AND created >= ? AND created < ?", prevSince, since),
		}
	}
	// identity: anonymous cards versus cards with an optional device key, and how many people ever created a key
	rep["identity"] = map[string]any{
		"anonymous":       one("SELECT COUNT(*) FROM receipt r WHERE "+ok1+" AND r.device_id LIKE 'an\\_%' ESCAPE '\\'", args...),
		"device":          one("SELECT COUNT(*) FROM receipt r WHERE "+ok1+" AND r.device_id NOT LIKE 'an\\_%' ESCAPE '\\'", args...),
		"keys":            one("SELECT COUNT(*) FROM device WHERE kind<>'anon'"),
		"keys_with_cards": one("SELECT COUNT(DISTINCT device_id) FROM receipt WHERE device_id NOT LIKE 'an\\_%' ESCAPE '\\'"),
		"keys_active":     one("SELECT COUNT(*) FROM (SELECT device_id FROM receipt WHERE device_id NOT LIKE 'an\\_%' ESCAPE '\\' GROUP BY device_id HAVING COUNT(*)>=2)"),
	}
	rep["by_variant"] = s.qrows("SELECT r.variant AS variant, COUNT(*) AS receipts, COUNT(DISTINCT r.device_id) AS devices FROM receipt r WHERE "+ok1+" GROUP BY r.variant ORDER BY receipts DESC", args...)
	rep["by_class"] = s.qrows(`SELECT r.variant AS variant, r.task_type AS task_type, r.subtype AS subtype, COUNT(*) AS receipts,
		COUNT(DISTINCT r.device_id) AS devices, COUNT(DISTINCT r.model) AS models,
		COUNT(DISTINCT CASE WHEN EXISTS(SELECT 1 FROM outcome o WHERE o.receipt_id=r.id) THEN r.id END) AS with_outcome,
		SUM(r.self_outcome<>'unknown') AS known, SUM(r.self_outcome='success') AS success_n,
		ROUND(100.0*SUM(r.self_outcome='success')/NULLIF(SUM(r.self_outcome<>'unknown'),0)) AS self_success_pct, MAX(r.ts) AS last_ts, SUM(r.imported) AS imported
		FROM receipt r WHERE `+ok1+` GROUP BY 1,2,3 ORDER BY receipts DESC LIMIT 200`, args...)
	rep["by_model"] = s.qrows(`SELECT r.model AS model, r.variant AS variant, COUNT(*) AS receipts, COUNT(DISTINCT r.device_id) AS devices,
		SUM(r.self_outcome<>'unknown') AS known, ROUND(100.0*SUM(r.self_outcome='success')/NULLIF(SUM(r.self_outcome<>'unknown'),0)) AS self_success_pct, CAST(AVG(NULLIF(r.duration_s,0)) AS INTEGER) AS avg_duration_s,
		CAST(AVG(NULLIF(r.tokens_out,0)) AS INTEGER) AS avg_tokens_out, ROUND(SUM(r.cost_usd),2) AS cost_usd
		FROM receipt r WHERE `+ok1+` GROUP BY 1,2 ORDER BY receipts DESC LIMIT 50`, args...)
	rep["by_harness"] = s.qrows("SELECT r.harness AS harness, COUNT(*) AS receipts, COUNT(DISTINCT r.device_id) AS devices FROM receipt r WHERE "+ok1+" GROUP BY 1 ORDER BY receipts DESC LIMIT 30", args...)
	rep["stack"] = s.qrows("SELECT k.token AS token, COUNT(*) AS receipts FROM receipt_stack k JOIN receipt r ON r.id=k.receipt_id WHERE "+ok1+" GROUP BY 1 ORDER BY receipts DESC LIMIT 25", args...)
	rep["approach"] = s.qrows("SELECT j.value AS tag, COUNT(*) AS receipts FROM receipt r, json_each(r.approach) j WHERE "+ok1+" GROUP BY 1 ORDER BY receipts DESC LIMIT 25", args...)
	rep["failure_tags"] = s.qrows("SELECT j.value AS tag, COUNT(*) AS receipts FROM receipt r, json_each(r.ftags) j WHERE "+ok1+" GROUP BY 1 ORDER BY receipts DESC LIMIT 25", args...)
	ctx := map[string]any{}
	for _, c := range []string{"spec", "autonomy", "grounding", "audience", "files_b", "loc_b", "io_in", "io_out", "size"} {
		ctx[c] = s.qrows("SELECT r."+c+" AS value, COUNT(*) AS receipts FROM receipt r WHERE "+ok1+" AND r."+c+" <> '' GROUP BY 1 ORDER BY receipts DESC", args...)
	}
	rep["distributions"] = ctx
	rep["outcome_signals"] = s.qrows(`SELECT r.variant AS variant, o.source AS source, COUNT(*) AS outcomes,
		SUM(o.committed=1) AS committed, SUM(o.ci_passed=1) AS ci_passed, SUM(o.pr_merged=1) AS pr_merged, SUM(o.survived_7d=1) AS survived_7d,
		SUM(o.accepted=1) AS accepted, SUM(o.accepted=0) AS rejected, SUM(o.reused=1) AS reused, ROUND(AVG(o.edited),2) AS avg_edited
		FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE `+ok1+` GROUP BY 1,2`, args...)
	rep["quarantine"] = s.qrows("SELECT r.qreason AS reason, COUNT(*) AS receipts, COUNT(DISTINCT r.device_id) AS devices FROM receipt r WHERE "+where+" AND r.status <> 'ok' GROUP BY 1 ORDER BY receipts DESC", args...)
	rep["daily"] = s.qrows("SELECT date(r.ts,'unixepoch') AS day, r.variant AS variant, COUNT(*) AS receipts FROM receipt r WHERE "+ok1+" GROUP BY 1,2 ORDER BY 1", args...)
	size, bname := bucketFor(secs)
	rep["bucket"] = map[string]any{"seconds": size, "name": bname}
	rep["timeline"] = s.timeline(ok1, args, size)
	rep["growth"] = s.growth(since, size)
	rep["backlog"] = s.backlog()
	rep["feedback"] = s.feedback(since)
	rep["published"] = s.published()
	rep["integrity"] = s.integrity(ok1, args)
	rep["declared"] = s.declared(ok1, args)
	rep["other_share"] = s.otherShare(ok1, args)
	rep["bursts"] = s.bursts(since)
	rep["verified_weekly"] = s.verifiedWeekly(since)
	rep["sent_figures"] = s.sentFigures(ok1, args)
	rep["ignored_fields"] = s.st.counts("ignored:", since)
	rep["deleted"] = s.st.counts("deleted:", since) // cards their senders deleted: all, and those that had counted as failures
	rep["not_sent"] = map[string]int{"declined": s.st.counts("declined", since)[""], "lost": s.st.counts("lost", since)[""]}
	rep["top_devices"] = s.qrows("SELECT substr(r.device_id,1,11) AS device, COUNT(*) AS receipts, COUNT(DISTINCT r.model) AS models, SUM(r.status<>'ok') AS quarantined, MAX(r.ts) AS last_ts FROM receipt r WHERE "+where+" GROUP BY r.device_id ORDER BY receipts DESC LIMIT 15", args...)
	rep["data_quality"] = s.qrows(`SELECT r.variant AS variant, COUNT(*) AS receipts,
		SUM(r.tok_src <> '') AS with_tokens, SUM(r.tok_src = 'measured') AS tokens_measured,
		SUM(r.dur_src <> '') AS with_duration, SUM(r.dur_src = 'measured') AS duration_measured, SUM(r.dur_src = 'inferred') AS duration_inferred,
		SUM(r.cost_usd > 0) AS with_cost, SUM(r.subtype <> '' AND r.subtype <> 'other') AS with_subtype,
		SUM(r.stack_state = 'missing') AS stack_missing, SUM(r.size_state = 'missing') AS size_missing, SUM(r.size_state = 'derived') AS size_derived
		FROM receipt r WHERE `+ok1+` GROUP BY 1`, args...)
	rep["notes"] = map[string]string{
		"published": "Answers exist from the first report (min_n). A result page is indexed and listed in the sitemap once a class has index_min_n reports.",
		"scope":     "Everything above includes data below the publication threshold. Quarantined receipts are listed separately and excluded from all other tables.",
		"dates":     "The range filters by when the work happened (receipt time), not when it was uploaded. Imported history keeps its original dates, so it only shows under wider ranges (90d or all); the Imported tile counts it regardless of range.",
		"growth":    "Growth counts live receipts only (imported history is not engagement). Active devices are devices that sent a live receipt in the last 1, 7 or 30 days, whatever the range. Activation is the share of devices registered in the range that sent a first receipt.",
		"backlog":   "Backlog is live receipts that have no outcome yet. The client settles code receipts after a day (CI), a week (survival) and two weeks (rewrites), so a young backlog is normal; an old one is not.",
		"success":   "Self success is the share of receipts reporting success among those with a known outcome. Receipts with outcome unknown (imported history without git evidence) are left out of it.",
	}
	return rep
}

func (s *Server) hProduct(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.buildProduct(r.URL.Query()))
}
