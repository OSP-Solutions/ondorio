package main

import (
	"math"
	"sort"
	"time"
)

// Trust weights: client-verified outcomes count fully, agent-reported signals
// half, bare self-reports only a little. Tags are learned only from rows with
// weight >= 0.5 so self-reports alone can never create advice.
const (
	wVerified = 1.0
	wAgent    = 0.5
	wSelf     = 0.2
)

func evaluate(r *recRow) (success bool, weight float64, verified bool) {
	w := wAgent
	if r.client {
		w = wVerified
	}
	switch {
	case r.accepted != nil || r.reused != nil: // general variant: was the output actually used?
		ok := (r.accepted == nil || *r.accepted) && (r.reused == nil || *r.reused) && (r.edited == nil || *r.edited < 0.5)
		return ok, w, r.client
	case r.surv != nil:
		ok := *r.surv && (r.rewritten == nil || *r.rewritten < 0.5)
		return ok, w, r.client
	case r.committed != nil && !*r.committed:
		return false, w, r.client
	case r.ci != nil && !*r.ci:
		return false, w, r.client
	case (r.pr != nil && *r.pr) || (r.ci != nil && *r.ci):
		return true, w, r.client
	}
	if r.self == "unknown" { // no evidence either way: a data point for cost and duration, never for success
		return false, 0, false
	}
	return r.self == "success", wSelf, false
}

type ModelRow struct {
	Model        string   `json:"model"`
	Success      float64  `json:"success"`
	CILo         float64  `json:"ci_lo"`
	CIHi         float64  `json:"ci_hi"`
	N            int      `json:"n"`
	NVerified    int      `json:"n_verified"`
	NIndependent int      `json:"n_independent"`
	CostP50      *float64 `json:"cost_p50_usd"`
	DurationP50  *int     `json:"duration_p50_s"`
	EditedP50    *float64 `json:"edited_p50,omitempty"` // normal mode: median share of the output changed by hand (0-1)
	ReuseRate    *float64 `json:"reuse_rate,omitempty"` // normal mode: share of outputs reused later (of those reported)
	AsOf         string   `json:"as_of"`                // date of the newest attempt behind this row
	MedianAgeD   int      `json:"median_age_days"`      // median age of the attempts behind this row
	WithinBudget *bool    `json:"within_budget,omitempty"`
}

type TagRow struct {
	Tag  string `json:"tag"`
	Desc string `json:"desc"`
	N    int    `json:"n_independent"`
}

type Agg struct {
	Models     []ModelRow
	Approaches []TagRow
	Pitfalls   []TagRow
	Receipts   int
	Verified   int
}

func r3(x float64) float64 { return math.Round(x*1000) / 1000 }

func wilson(p, n float64) (float64, float64) {
	if n <= 0 {
		return 0, 1
	}
	z := 1.96
	d := 1 + z*z/n
	c := p + z*z/(2*n)
	m := z * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
	return math.Max(0, (c-m)/d), math.Min(1, (c+m)/d)
}

func median(v []float64) float64 {
	sort.Float64s(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// A contributor count is the smaller of "distinct repos" and "distinct devices". One device reporting from many repos is still one
// contributor; one repo reported by many devices is still one repo. Either way it cannot be inflated by splitting.
func independentCount(repos, devices int) int {
	if repos < devices {
		return repos
	}
	return devices
}

func (m *acc) contributors() int { return independentCount(len(m.indep), len(m.devs)) }

type pairSet struct{ repos, devs map[string]bool }

func newPairSet() *pairSet { return &pairSet{map[string]bool{}, map[string]bool{}} }
func (p *pairSet) add(repo, dev string) {
	p.repos[repo], p.devs[dev] = true, true
}
func (p *pairSet) count() int { return independentCount(len(p.repos), len(p.devs)) }

type acc struct {
	n, nv            int
	wsum, ssum       float64
	indep            map[string]bool // repos (or devices without a repo) that reported
	devs             map[string]bool // devices that reported
	contrib          map[string]float64
	costs, durs      []float64
	edits            []float64
	reuseN, reuseYes int
	newest           int64
	ages             []float64 // days since each attempt was recorded
}

func aggregate(rows []recRow, minN int, variant string, rep func(dev string) (float64, bool)) Agg {
	models := map[string]*acc{}
	tagInd := map[bool]map[string]*pairSet{true: {}, false: {}}
	a := Agg{Receipts: len(rows)}
	for i := range rows {
		r := &rows[i]
		ok, w, ver := evaluate(r)
		baseW := w // tag eligibility uses the evidence quality, not the contributor's reputation
		rw, counts := rep(r.dev)
		w *= rw
		mname := canonModel(r.model) // spellings of one model id are one model
		m := models[mname]
		if m == nil {
			m = &acc{indep: map[string]bool{}, devs: map[string]bool{}, contrib: map[string]float64{}}
			models[mname] = m
		}
		m.n++
		if ver {
			m.nv++
			a.Verified++
		}
		if room := contribCap - m.contrib[r.indep]; w > room { // one repo/device cannot dominate a model's tally
			w = max(room, 0)
		}
		m.contrib[r.indep] += w
		m.wsum += w
		if ok {
			m.ssum += w
		}
		if r.ts > m.newest {
			m.newest = r.ts
		}
		m.ages = append(m.ages, math.Max(0, float64(time.Now().Unix()-r.ts)/86400))
		// Following Ondorio's own recommendation is not independent evidence: it still counts as
		// a data point, but not toward the independent-contributor minimum or tag learning.
		fresh := r.derived != "ondorio" && baseW > 0
		if counts && fresh {
			m.indep[r.indep] = true
			m.devs[r.dev] = true
		}
		if r.cost > 0 {
			m.costs = append(m.costs, r.cost)
		}
		if r.dur > 0 {
			m.durs = append(m.durs, float64(r.dur))
		}
		if r.edited != nil {
			m.edits = append(m.edits, *r.edited)
		}
		if r.reused != nil {
			m.reuseN++
			if *r.reused {
				m.reuseYes++
			}
		}
		if baseW >= wAgent && counts && fresh {
			tags := r.approach
			if !ok {
				tags = r.ftags
			}
			for _, t := range tags {
				if tagInd[ok][t] == nil {
					tagInd[ok][t] = newPairSet()
				}
				tagInd[ok][t].add(r.indep, r.dev)
			}
		}
	}
	for name, m := range models {
		if m.contributors() < minN {
			continue
		}
		if m.wsum <= 0 {
			continue
		}
		p := m.ssum / m.wsum
		lo, hi := wilson(p, m.wsum)
		row := ModelRow{Model: name, Success: r3(p), CILo: r3(lo), CIHi: r3(hi), N: m.n, NVerified: m.nv, NIndependent: m.contributors()}
		row.AsOf = time.Unix(m.newest, 0).UTC().Format("2006-01-02")
		row.MedianAgeD = int(median(m.ages))
		if len(m.costs) > 0 {
			c := r3(median(m.costs))
			row.CostP50 = &c
		}
		if len(m.durs) > 0 {
			d := int(median(m.durs))
			row.DurationP50 = &d
		}
		if len(m.edits) > 0 {
			e := r3(median(m.edits))
			row.EditedP50 = &e
		}
		if m.reuseN > 0 {
			u := r3(float64(m.reuseYes) / float64(m.reuseN))
			row.ReuseRate = &u
		}
		a.Models = append(a.Models, row)
	}
	sort.Slice(a.Models, func(i, j int) bool {
		x, y := a.Models[i], a.Models[j]
		if x.Success != y.Success {
			return x.Success > y.Success
		}
		if x.N != y.N {
			return x.N > y.N
		}
		return x.Model < y.Model
	})
	a.Approaches = topTags(tagInd[true], approachFor(variant), minN)
	a.Pitfalls = topTags(tagInd[false], failuresFor(variant), minN)
	return a
}

func topTags(src map[string]*pairSet, desc map[string]string, minN int) []TagRow {
	var out []TagRow
	for t, set := range src {
		d, known := desc[t]
		if !known || set.count() < minN {
			continue
		}
		out = append(out, TagRow{Tag: t, Desc: d, N: set.count()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].Tag < out[j].Tag
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}
