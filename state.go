package main

import (
	"fmt"
	"net/http"
)

// hStatePage is the public "state of the data" page: how many receipts, from how many independent contributors, how much of it is
// live versus imported history, and which task types already have enough independent contributors to show results. It never shows
// a per-model figure (those only appear on category pages, behind the same minimum-contributors rule) and never lists a task type
// that has not reached that minimum.
func (s *Server) hStatePage(w http.ResponseWriter, r *http.Request) {
	cacheable(w)
	var receipts, live, imported, verified, contributors, taskTypes int
	q := func(dst *int, sql string) { s.st.db.QueryRow(sql).Scan(dst) }
	q(&receipts, `SELECT COUNT(*) FROM receipt WHERE status='ok'`)
	q(&live, `SELECT COUNT(*) FROM receipt WHERE status='ok' AND imported=0`)
	q(&imported, `SELECT COUNT(*) FROM receipt WHERE status='ok' AND imported=1`)
	q(&verified, `SELECT COUNT(DISTINCT o.receipt_id) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE o.source='client' AND r.status='ok'`)
	q(&contributors, `SELECT COUNT(DISTINCT device_id) FROM receipt WHERE status='ok'`)
	q(&taskTypes, `SELECT COUNT(*) FROM (SELECT 1 FROM receipt WHERE status='ok' GROUP BY variant, task_type)`)

	tasks, _ := s.publishedCells()
	var groups []group
	for _, vi := range variantInfos {
		g := group{Title: modeLabel(vi.variant) + ": task types with results", Desc: fmt.Sprintf("Each has at least one model reported by %d or more independent contributors.", s.cfg.MinN)}
		for _, c := range tasks {
			if c.Variant == vi.variant {
				g.Links = append(g.Links, link{Label: humanize(c.Task), URL: vi.base + "/" + c.Task})
			}
		}
		if len(g.Links) == 0 {
			g = group{Title: modeLabel(vi.variant) + ": no task type has results yet", Desc: fmt.Sprintf("A task type appears here once %d independent contributors have reported it.", s.cfg.MinN)}
		}
		groups = append(groups, g)
	}
	intro := fmt.Sprintf("%d receipts from %d contributors so far: %d reported live and %d imported from past sessions (imported history carries no weight until git evidence confirms it). %d have an outcome checked from git. %d of %d task types with receipts have enough independent contributors to show results.",
		receipts, contributors, live, imported, verified, len(tasks), taskTypes)
	crumbs := []crumb{{"Ondorio", "/"}, {"State of the data", "/state"}}
	p := &page{
		Title: "State of the Data: Ondorio Receipts and Coverage | Ondorio", Canon: s.cfg.Origin + "/state", Index: true, Crumbs: crumbs, Groups: groups,
		Desc: "How much outcome data Ondorio has, how many independent contributors are behind it, and which task types already have results. Counts only; no per-model figures below the minimum.",
		H1:   "State of the data", Intro: intro, JSON: "/v1/stats",
	}
	p.LD = ldJSON(map[string]any{"@context": "https://schema.org", "@graph": []any{breadcrumbLD(s.cfg.Origin, crumbs),
		map[string]any{"@type": "WebPage", "name": "State of the data", "url": s.cfg.Origin + "/state", "description": p.Desc}}})
	s.render(w, p)
}
