package main

import (
	"fmt"
	"net/http"
	"time"
)

// hStatePage is the public "state of the data" page: how many receipts, from how many independent contributors, how much of it is
// live versus imported history, and which task types already have enough independent contributors to show results. It never shows
// a per-model figure (those only appear on category pages, behind the same minimum-contributors rule) and never lists a task type
// that has not reached that minimum.
func (s *Server) hStatePage(w http.ResponseWriter, r *http.Request) {
	cacheable(w)
	var receipts, live, imported, verified, keyed, taskTypes, weighted int
	q := func(dst *int, sql string) { s.st.db.QueryRow(sql).Scan(dst) }
	q(&receipts, `SELECT COUNT(*) FROM receipt WHERE status='ok'`)
	q(&live, `SELECT COUNT(*) FROM receipt WHERE status='ok' AND imported=0`)
	q(&imported, `SELECT COUNT(*) FROM receipt WHERE status='ok' AND imported=1`)
	q(&verified, `SELECT COUNT(DISTINCT o.receipt_id) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE o.source='client' AND r.status='ok'`)
	q(&keyed, `SELECT COUNT(DISTINCT device_id) FROM receipt WHERE status='ok' AND device_id NOT LIKE 'an\_%' ESCAPE '\'`)
	q(&taskTypes, `SELECT COUNT(*) FROM (SELECT 1 FROM receipt WHERE status='ok' GROUP BY variant, task_type)`)

	// receipts that carry weight in results: reported live with a known outcome, or backed by a client-checked (git) outcome
	q(&weighted, `SELECT COUNT(*) FROM receipt r WHERE r.status='ok' AND ((r.imported=0 AND r.self_outcome<>'unknown') OR EXISTS(SELECT 1 FROM outcome o WHERE o.receipt_id=r.id AND o.source='client'))`)
	tasks, _ := s.publishedCells()
	var groups []group
	for _, vi := range variantInfos {
		g := group{Title: modeLabel(vi.variant) + ": task types with results", Desc: fmt.Sprintf("Each has reports from at least %d independent contributors (keyless cards are not counted as contributors). Other results can be read but are not listed here.", s.cfg.IndexMinN)}
		for _, c := range tasks {
			if c.Variant == vi.variant {
				g.Links = append(g.Links, link{Label: humanize(c.Task), URL: vi.base + "/" + c.Task})
			}
		}
		if len(g.Links) == 0 {
			g = group{Title: modeLabel(vi.variant) + ": no task type has results yet", Desc: fmt.Sprintf("A task type is listed here once %d independent contributors have reported on it. Keyless cards are not counted as contributors.", s.cfg.IndexMinN)}
		}
		groups = append(groups, g)
	}
	published := map[string]bool{}
	for _, c := range tasks {
		published[c.Variant+"/"+c.Task] = true
	}
	var progress []progressRow
	for _, c := range s.st.cellProgress() {
		if len(progress) >= 6 {
			break
		}
		if published[c.Variant+"/"+c.Task] || c.Contributors >= s.cfg.IndexMinN {
			continue
		}
		progress = append(progress, progressRow{
			Label: fmt.Sprintf("%s: %s", modeLabel(c.Variant), humanize(c.Task)), N: c.Contributors, Of: s.cfg.IndexMinN,
			Text: fmt.Sprintf("%d of %d contributors", c.Contributors, s.cfg.IndexMinN), URL: "/try?variant=" + c.Variant + "&task=" + c.Task})
	}
	weeks, weeksText := s.weeklyReceipts(12)
	tiles := []tile{
		{"Live or git-checked", fmt.Sprint(weighted), "reported live with a known outcome, or confirmed by git"},
		{"Recorded", fmt.Sprint(receipts), fmt.Sprintf("%d live, %d imported from past sessions", live, imported)},
		{"Keyed senders", fmt.Sprint(keyed), "distinct device keys; keyless cards are not counted"},
		{"Checked from git", fmt.Sprint(verified), "receipts with a client-measured outcome"},
		{"Task types with results", fmt.Sprintf("%d of %d", len(tasks), taskTypes), "of those that have receipts"},
	}
	intro := fmt.Sprintf("%d receipts were reported live with a known outcome or confirmed by git evidence, out of %d recorded. Senders with a device key: %d (keyless cards are not counted as senders). Imported history that git has not confirmed counts only at the lowest weight.",
		weighted, receipts, keyed)
	crumbs := []crumb{{"Ondorio", "/"}, {"State of the data", "/state"}}
	p := &page{
		Title: "State of the Data: Ondorio Receipts and Coverage | Ondorio", Canon: s.cfg.Origin + "/state", Index: true, Crumbs: crumbs, Groups: groups, Tiles: tiles, Progress: progress, Weeks: weeks, WeeksText: weeksText, ProgressDesc: fmt.Sprintf("Task types with fewer than %d independent contributors, so not listed above. Keyless cards are not counted as contributors. Answers are available from the first report.", s.cfg.IndexMinN),
		Desc: "How much outcome data Ondorio has, how many independent contributors are behind it, and which task types already have results. Counts only; no per-model figures below the minimum.",
		H1:   "State of the data", Intro: intro, JSON: "/v1/stats",
	}
	p.LD = ldJSON(map[string]any{"@context": "https://schema.org", "@graph": []any{breadcrumbLD(s.cfg.Origin, crumbs),
		map[string]any{"@type": "WebPage", "name": "State of the data", "url": s.cfg.Origin + "/state", "description": p.Desc}}})
	s.render(w, p)
}

type tile struct{ Label, Value, Hint string }

type progressRow struct {
	Label, Text, URL string
	N, Of            int
}

type weekBar struct {
	Label          string
	N              int
	Live, Imported int
	LivePct        int // heights of the two parts of the bar, percent of the busiest week
	ImpPct         int
}

// weeklyReceipts counts receipts per week (by the date of the work, newest last) for the last n weeks. Counts only.
func (s *Server) weeklyReceipts(n int) ([]weekBar, string) {
	const wk = 7 * 24 * 3600
	now := time.Now().Unix()
	counts, imp := make([]int, n), make([]int, n)
	rs, err := s.st.db.Query(`SELECT (?1 - ts) / ?2 AS w, COUNT(*), SUM(imported) FROM receipt WHERE status='ok' AND ts<=?1 AND ts>?1 - ?2 * ?3 GROUP BY w`, now, wk, n)
	if err == nil {
		defer rs.Close()
		for rs.Next() {
			var w, c, m int
			if rs.Scan(&w, &c, &m) == nil && w >= 0 && w < n {
				counts[n-1-w], imp[n-1-w] = c, m
			}
		}
	}
	max, total, imported := 0, 0, 0
	for i, c := range counts {
		total += c
		imported += imp[i]
		if c > max {
			max = c
		}
	}
	out := make([]weekBar, n)
	for i, c := range counts {
		start := time.Unix(now-int64(n-i)*wk, 0).UTC()
		out[i] = weekBar{Label: start.Format("Jan 2"), N: c, Live: c - imp[i], Imported: imp[i]}
		if max > 0 {
			out[i].LivePct, out[i].ImpPct = (c-imp[i])*100/max, imp[i]*100/max
		}
	}
	return out, fmt.Sprintf("%d receipts in the last %d weeks, by date of the work: %d reported live (solid), %d imported from past sessions (faded)", total, n, total-imported, imported)
}
