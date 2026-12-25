package main

import (
	"fmt"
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
	// anonWeight is the fixed weight multiplier of a card sent without a device key. Anonymous cards count toward every sample size and tag,
	// but they cannot ramp up like an established device and they never count as independent contributors.
	anonWeight = 0.3
	// A person's own thumbs-up or edit report (via a feedback link) sits between agent-reported and software-verified.
	wHuman = wAgent // the rating link is handed to the agent, so nothing proves a person used it
	// halfLifeDays is how fast old evidence fades: model versions and harnesses change monthly, so a result this old counts half.
	halfLifeDays = 45.0
)

// rulesVersion dates the scoring rules below, so a kept answer can be told apart from one computed under later rules.
const rulesVersion = "2026-12-25"

// recMinReports is how many reports a model needs before it can be recommended.
const recMinReports = 3

// evaluate scores one receipt: 1 success, 0.5 partial (bare self-report only), 0 failure.
func evaluate(r *recRow) (score float64, weight float64, verified bool) {
	w := wAgent
	switch {
	case r.client:
		w = wVerified
	case r.human:
		w = wHuman
	}
	switch {
	case r.accepted != nil || r.reused != nil: // general variant: was the output actually used?
		// an accepted output stays accepted when it was not reused; reuse decides only when nothing says whether it was accepted
		used := r.accepted != nil && *r.accepted || r.accepted == nil && *r.reused
		ok := used && (r.edited == nil || *r.edited < 0.5)
		return b2f(ok), w, r.client
	case r.ci != nil && !*r.ci: // failed CI outranks survival: broken work that stayed in the tree is not a success
		return 0, w, r.client
	case r.surv != nil:
		ok := *r.surv && (r.rewritten == nil || *r.rewritten < 0.5)
		return b2f(ok), w, r.client
	case r.committed != nil && !*r.committed:
		return 0, w, r.client
	case r.pr != nil && !*r.pr && r.ci != nil: // passing checks on a change that was not merged are not a success
		return 0, w, r.client
	case (r.pr != nil && *r.pr) || (r.ci != nil && *r.ci):
		return 1, w, r.client
	}
	if r.self == "unknown" { // no evidence either way: a data point for cost and duration, never for success
		return 0, 0, false
	}
	if r.self == "partial" {
		return 0.5, wSelf, false
	}
	return b2f(r.self == "success"), wSelf, false
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

type ModelRow struct {
	Model        string   `json:"model,omitempty"`
	Stack        string   `json:"stack,omitempty"` // set instead of model when grouping by stack
	Success      float64  `json:"success"`
	CILo         float64  `json:"ci_lo"`
	CIHi         float64  `json:"ci_hi"`
	N            int      `json:"n"`
	EffectiveN   float64  `json:"effective_n"` // evidence weight after trust and recency; the interval is computed from this
	NVerified    int      `json:"n_verified"`
	NIndependent int      `json:"n_independent"`
	NAnonymous   int      `json:"n_anonymous"`
	Confidence   string   `json:"confidence"`
	CostP50      *float64 `json:"cost_p50_usd"`
	DurationP50  *int     `json:"duration_p50_s"`
	EditedP50    *float64 `json:"edited_p50,omitempty"` // normal mode: median share of the output changed by hand (0-1)
	ReuseRate    *float64 `json:"reuse_rate,omitempty"` // normal mode: share of outputs reused later (of those reported)
	AsOf         string   `json:"as_of"`                // date of the newest attempt behind this row
	MedianAgeD   int      `json:"median_age_days"`      // median age of the attempts behind this row
	WithinBudget *bool    `json:"within_budget,omitempty"`
	// what the figures above rest on
	NVerifiedOK   int     `json:"n_verified_success"` // client-checked receipts that succeeded; n_verified minus this failed
	VerifiedShare float64 `json:"verified_share"`     // share of effective_n that is client-checked
	NImported     int     `json:"n_imported"`         // imported history among n
	NUnknown      int     `json:"n_unknown"`          // no outcome known: in n, not in success
	NProvisional  int     `json:"n_provisional"`      // counted as survived, rewrite share not yet measured
	CostN         int     `json:"cost_n"`             // reports behind cost_p50_usd
	DurationN     int     `json:"duration_n"`         // reports behind duration_p50_s
	Freshness     string  `json:"freshness"`          // newest report: fresh (14 days), aging (60 days) or stale; independent of confidence
}

type TagRow struct {
	Tag  string `json:"tag"`
	Desc string `json:"desc"`
	N    int    `json:"n_independent"`
	// approaches only: receipts carrying the tag with a known outcome, and how many of them succeeded
	Attempts  int `json:"attempts,omitempty"`
	Succeeded int `json:"succeeded,omitempty"`
}

type Agg struct {
	Models     []ModelRow
	Approaches []TagRow
	Pitfalls   []TagRow
	Receipts   int
	Verified   int
	Anonymous  int // receipts sent without a device key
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

// A contributor count is the smaller of "distinct repos" and "distinct devices", so one device reporting from many repos is still one
// contributor. Repository hashes are salted per device key: devices count as one repository only when they share a key (ONDORIO_KEY).
func independentCount(repos, devices int) int {
	if repos < devices {
		return repos
	}
	return devices
}

func (m *acc) contributors() int { return independentCount(len(m.indep), len(m.devs)) }

// reach is how many distinct reports stand behind a tally: independent contributors plus anonymous cards.
func (m *acc) reach() int { return m.contributors() + m.anonN }

type pairSet struct{ repos, devs map[string]bool }

func newPairSet() *pairSet { return &pairSet{map[string]bool{}, map[string]bool{}} }
func (p *pairSet) add(repo, dev string) {
	p.repos[repo], p.devs[dev] = true, true
}
func (p *pairSet) count() int { return independentCount(len(p.repos), len(p.devs)) }

type acc struct {
	n, nv, anonN     int
	wsum, ssum       float64
	indep            map[string]bool // repos (or devices without a repo) that reported
	devs             map[string]bool // devices that reported
	contrib          map[string]float64
	costs, durs      []float64
	edits            []float64
	reuseN, reuseYes int
	newest           int64
	ages             []float64 // days since each attempt was recorded

	nvOK, imported, unknown, provisional int
	vsum                                 float64 // weight that is client-checked
}

// aggOpts tunes aggregateWith. GroupBy is "" or "model" (one row per model) or "stack" (one row per stack token).
type aggOpts struct {
	GroupBy  string
	HalfLife float64   // recency half-life in days; 0 turns decay off
	Now      time.Time // zero means time.Now()
}

func aggregate(rows []recRow, minN int, variant string, rep func(dev string) (float64, bool)) Agg {
	return aggregateWith(rows, minN, variant, rep, aggOpts{HalfLife: halfLifeDays})
}

// decay is the weight multiplier for evidence of the given age: 1 today, 0.5 after one half-life. Rows with no timestamp are not decayed.
func decay(ageDays, halfLife float64) float64 {
	if halfLife <= 0 || ageDays <= 0 {
		return 1
	}
	return math.Pow(0.5, ageDays/halfLife)
}

func aggregateWith(rows []recRow, minN int, variant string, rep func(dev string) (float64, bool), o aggOpts) Agg {
	groups := map[string]*acc{}
	tagInd := map[bool]map[string]*pairSet{true: {}, false: {}}
	a := Agg{Receipts: len(rows)}
	tried, won := map[string]int{}, map[string]int{}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	for i := range rows {
		r := &rows[i]
		score, w, ver := evaluate(r)
		ok := score >= 1
		baseW := w // tag eligibility uses the evidence quality, not the contributor's reputation
		rw, counts := rep(r.dev)
		tagOK, indepKey := counts, r.indep
		if r.anon { // anonymous: fixed weight, counts toward n and tags, never toward independent contributors, no shared contributor cap
			rw, counts, tagOK, indepKey = anonWeight, false, true, r.dev
			a.Anonymous++
		}
		w *= rw
		age := 0.0
		if r.ts > 0 {
			age = math.Max(0, float64(now.Unix()-r.ts)/86400)
			w *= decay(age, o.HalfLife)
		}
		var keys []string
		if o.GroupBy == "stack" {
			for _, t := range uniq(r.stack) {
				if t != "unknown" { // "unknown" means the sender gave no stack
					keys = append(keys, t)
				}
			}
		} else {
			keys = []string{canonModel(r.model)} // spellings of one model id are one model
		}
		// Following Ondorio's own recommendation is not independent evidence: it still counts as
		// a data point, but not toward the independent-contributor minimum or tag learning.
		fresh := r.derived != "ondorio" && baseW > 0
		if ver {
			a.Verified++
		}
		for _, key := range keys {
			m := groups[key]
			if m == nil {
				m = &acc{indep: map[string]bool{}, devs: map[string]bool{}, contrib: map[string]float64{}}
				groups[key] = m
			}
			m.n++
			if ver {
				m.nv++
				if ok {
					m.nvOK++
				}
			}
			if r.imported {
				m.imported++
			}
			if baseW == 0 {
				m.unknown++
			}
			if r.surv != nil && *r.surv && r.rewritten == nil {
				m.provisional++
			}
			kw := w
			if room := contribCap - m.contrib[indepKey]; kw > room { // one repo/device cannot dominate a tally
				kw = max(room, 0)
			}
			m.contrib[indepKey] += kw
			m.wsum += kw
			m.ssum += kw * score
			if ver {
				m.vsum += kw
			}
			if r.ts > m.newest {
				m.newest = r.ts
			}
			m.ages = append(m.ages, age)
			if counts && fresh {
				m.indep[r.indep] = true
				m.devs[r.dev] = true
			}
			if r.anon && fresh {
				m.anonN++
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
		}
		if baseW > 0 && tagOK && r.derived != "ondorio" {
			for _, t := range uniq(r.approach) {
				tried[t]++
				if ok {
					won[t]++
				}
			}
		}
		if baseW >= wAgent && tagOK && fresh {
			tags := r.approach
			if !ok {
				tags = r.ftags
			}
			for _, t := range tags {
				if tagInd[ok][t] == nil {
					tagInd[ok][t] = newPairSet()
				}
				tagInd[ok][t].add(indepKey, r.dev)
			}
		}
	}
	for name, m := range groups {
		if m.reach() < minN {
			continue
		}
		if m.wsum <= 0 {
			continue
		}
		p := m.ssum / m.wsum
		lo, hi := wilson(p, m.wsum)
		row := ModelRow{Success: r3(p), CILo: r3(lo), CIHi: r3(hi), N: m.n, EffectiveN: r3(m.wsum), NVerified: m.nv, NIndependent: m.contributors(), NAnonymous: m.anonN, Confidence: confidenceFor(m.reach(), m.nv, m.n)}
		if o.GroupBy == "stack" {
			row.Stack = name
		} else {
			row.Model = name
		}
		row.AsOf = time.Unix(m.newest, 0).UTC().Format("2006-01-02")
		row.MedianAgeD = int(median(m.ages))
		row.NVerifiedOK, row.NImported, row.NUnknown, row.NProvisional = m.nvOK, m.imported, m.unknown, m.provisional
		row.VerifiedShare = r3(m.vsum / m.wsum)
		row.CostN, row.DurationN = len(m.costs), len(m.durs)
		row.Freshness = freshness(now.Unix() - m.newest)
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
	// Rank by the interval's lower bound, not the raw rate: three wins in three tries (lower bound ~0.44) must not outrank 170 wins in 200.
	sort.Slice(a.Models, func(i, j int) bool {
		x, y := a.Models[i], a.Models[j]
		if x.CILo != y.CILo {
			return x.CILo > y.CILo
		}
		if x.N != y.N {
			return x.N > y.N
		}
		if x.Success != y.Success {
			return x.Success > y.Success
		}
		if x.Model != y.Model {
			return x.Model < y.Model
		}
		return x.Stack < y.Stack
	})
	a.Approaches = topTags(tagInd[true], approachFor(variant), minN)
	a.Pitfalls = topTags(tagInd[false], failuresFor(variant), minN)
	for i := range a.Approaches {
		a.Approaches[i].Attempts, a.Approaches[i].Succeeded = tried[a.Approaches[i].Tag], won[a.Approaches[i].Tag]
	}
	return a
}

// pickRecommended names a model only when it is clearly ahead: among the models within budget, the top one's interval must sit entirely
// above the runner-up's. Otherwise there is no recommendation, and the note says why. It also flags each model against the budget.
func pickRecommended(models []ModelRow, budget float64) (rec any, note string) {
	var cand []*ModelRow
	for i := range models {
		m := &models[i]
		if budget > 0 {
			if m.CostP50 == nil { // unknown cost cannot be shown to fit
				continue
			}
			ok := *m.CostP50 <= budget
			m.WithinBudget = &ok
			if !ok {
				continue
			}
		}
		cand = append(cand, m)
	}
	switch {
	case len(cand) == 0:
		return nil, "no model with enough evidence has a known cost within the budget"
	case cand[0].N < recMinReports:
		return nil, fmt.Sprintf("the leading model has fewer than %d reports, too few to recommend it", recMinReports)
	case len(cand) == 1 && cand[0].Success <= 0.5:
		// nothing to compare it with, so it must at least succeed more often than not
		return nil, "only one model has results, and it has not succeeded more often than not, so it is not recommended"
	}
	// the runner-up always has to be beaten; further models only once they have enough reports to mean something
	for i, m := range cand[1:] {
		if (i == 0 || m.N >= recMinReports) && cand[0].CILo <= m.CIHi {
			return nil, "no clear winner yet: the confidence intervals of the top models overlap, so more reports are needed before one is recommended"
		}
	}
	if len(cand) == 1 && len(models) > 1 {
		return cand[0].Model, "it is the only model with a known cost within the budget, so it was not compared with the others"
	}
	return cand[0].Model, ""
}

func freshness(ageSeconds int64) string {
	switch days := ageSeconds / 86400; {
	case days <= 14:
		return "fresh"
	case days <= 60:
		return "aging"
	}
	return "stale"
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
