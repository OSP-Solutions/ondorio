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
	// wLate is a rating given through that link after its 7 days: the person is further from the work by then.
	wLate = wSelf
	// halfLifeDays is how fast old evidence fades: model versions and harnesses change monthly, so a result this old counts half.
	halfLifeDays = 45.0
)

// rulesVersion dates the scoring rules below, so a kept answer can be told apart from one computed under later rules.
const rulesVersion = "2026-12-26"

// A model is recommended only with recMinReports reports that have a known outcome, from at least recMinSenders senders. A device
// with a key is one sender; keyless cards cannot be told apart, so all of them together count as at most one.
const (
	recMinReports = 3
	recMinSenders = 2
)

// Bits of recRow.byClient and recRow.byHuman, one per outcome signal, in the order of outcomeCols.
const (
	bCommitted uint8 = 1 << iota
	bCI
	bPR
	bSurv
	bRewritten
	bAccepted
	bEdited
	bReused
)

// only keeps the signals named in mask.
func (r recRow) only(mask uint8) recRow {
	if mask&bCommitted == 0 {
		r.committed = nil
	}
	if mask&bCI == 0 {
		r.ci = nil
	}
	if mask&bPR == 0 {
		r.pr = nil
	}
	if mask&bSurv == 0 {
		r.surv = nil
	}
	if mask&bRewritten == 0 {
		r.rewritten = nil
	}
	if mask&bAccepted == 0 {
		r.accepted = nil
	}
	if mask&bEdited == 0 {
		r.edited = nil
	}
	if mask&bReused == 0 {
		r.reused = nil
	}
	return r
}

// verdict says what the signals decide, if anything.
func verdict(r recRow) (ok, decided bool) {
	switch {
	case r.accepted != nil || r.reused != nil: // general variant: was the output actually used?
		// an accepted output stays accepted when it was not reused; reuse decides only when nothing says whether it was accepted
		used := r.accepted != nil && *r.accepted || r.accepted == nil && *r.reused
		return used && (r.edited == nil || *r.edited < 0.5), true
	case r.edited != nil: // changed by hand, so it was used: the same threshold decides on its own
		return *r.edited < 0.5, true
	case r.ci != nil && !*r.ci: // failed CI outranks survival: broken work that stayed in the tree is not a success
		return false, true
	case r.surv != nil:
		return *r.surv && (r.rewritten == nil || *r.rewritten < 0.5), true
	case r.committed != nil && !*r.committed:
		return false, true
	case r.pr != nil && !*r.pr && r.ci != nil: // passing checks on a change that was not merged are not a success
		return false, true
	case (r.pr != nil && *r.pr) || (r.ci != nil && *r.ci):
		return true, true
	}
	return false, false
}

// evaluate scores one receipt: 1 success, 0.5 partial (bare self-report only), 0 failure.
func evaluate(r *recRow) (score float64, weight float64, verified bool) {
	byClient, byHuman := r.byClient, r.byHuman
	if r.client && byClient == 0 { // no per-signal sources recorded: every signal is from the row's source
		byClient = 0xff
	}
	if r.human && byHuman == 0 {
		byHuman = 0xff
	}
	// The strongest source that can decide does: git checks, then the rating link, then the agent. So a weaker source
	// can neither overturn a stronger verdict nor borrow its weight.
	for _, t := range []struct {
		mask     uint8
		w        float64
		verified bool
	}{{byClient, wVerified, true}, {byClient | byHuman, wHuman, false}, {0xff &^ r.byLate, wAgent, false}, {0xff, wLate, false}} {
		if ok, decided := verdict(r.only(t.mask)); decided {
			return b2f(ok), t.w, t.verified
		}
	}
	// A commit with nothing after it (the "Yes" on /me) is a reported success: it weighs what a reported "No" weighs and is never
	// git-checked. A sender who reported fail or partial keeps that. Imported history is left out, as it only ever reports commits.
	if !r.imported && r.committed != nil && *r.committed && r.pr == nil && (r.self == "success" || r.self == "unknown") {
		return 1, wAgent, false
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
	Model        string  `json:"model,omitempty"`
	Stack        string  `json:"stack,omitempty"` // set instead of model when grouping by stack
	Success      float64 `json:"success"`
	CILo         float64 `json:"ci_lo"`
	CIHi         float64 `json:"ci_hi"`
	N            int     `json:"n"`
	EffectiveN   float64 `json:"effective_n"` // evidence weight after trust and recency; the interval is computed from this
	NVerified    int     `json:"n_verified"`
	NIndependent int     `json:"n_independent"`
	NAnonymous   int     `json:"n_anonymous"`
	NRepos       int     `json:"n_repos"`    // distinct repositories behind n_independent (a report with no repository hash counts as its device)
	NDevices     int     `json:"n_devices"`  // distinct devices behind n_independent; n_independent is the smaller of the two
	NDisputed    int     `json:"n_disputed"` // reports where two sources gave opposite answers to the same yes/no signal
	// release dates named by model ids in this row's reports (YYYYMMDD, newest 10): the row pools them, and reports that name none
	SnapshotDates []string `json:"snapshot_dates,omitempty"`
	Confidence    string   `json:"confidence"`
	CostP50       *float64 `json:"cost_p50_usd"`
	DurationP50   *int     `json:"duration_p50_s"`
	EditedP50     *float64 `json:"edited_p50,omitempty"` // normal mode: median share of the output changed by hand (0-1)
	ReuseRate     *float64 `json:"reuse_rate,omitempty"` // normal mode: share of outputs reused later (of those reported)
	AsOf          string   `json:"as_of"`                // date of the newest attempt with a known outcome behind this row
	MedianAgeD    int      `json:"median_age_days"`      // median age of the attempts with a known outcome behind this row
	WithinBudget  *bool    `json:"within_budget,omitempty"`
	// what the figures above rest on
	NVerifiedOK   int     `json:"n_verified_success"` // client-checked receipts that succeeded; n_verified minus this failed
	VerifiedShare float64 `json:"verified_share"`     // share of effective_n that is client-checked
	NImported     int     `json:"n_imported"`         // imported history among n
	NUnknown      int     `json:"n_unknown"`          // no outcome known: in n, not in success
	NProvisional  int     `json:"n_provisional"`      // counted as survived, rewrite share not yet measured
	CostN         int     `json:"cost_n"`             // reports behind cost_p50_usd
	DurationN     int     `json:"duration_n"`         // reports behind duration_p50_s
	Freshness     string  `json:"freshness"`          // newest report: fresh (14 days), aging (60 days) or stale; stale lowers confidence a step
	// left out when zero or absent
	NSelfReport         int        `json:"n_self_report,omitempty"` // scored on the sender's own word alone, with no outcome reported
	NOld                int        `json:"n_old,omitempty"`         // known outcomes too old to count toward a recommendation
	NExcluded           int        `json:"n_excluded,omitempty"`    // in n but given no weight because the caller asked (exclude=)
	EditedN             int        `json:"edited_n,omitempty"`      // reports behind edited_p50
	ReuseN              int        `json:"reuse_n,omitempty"`       // reports behind reuse_rate
	CostP90             *float64   `json:"cost_p90_usd,omitempty"`
	DurationP90         *int       `json:"duration_p90_s,omitempty"`
	DurationSource      string     `json:"duration_source,omitempty"`         // "inferred" when duration_p50_s is time from preflight to receipt
	DurationInferredP50 *int       `json:"duration_inferred_p50_s,omitempty"` // beside sent durations: the inferred ones, kept apart
	DurationInferredN   int        `json:"duration_inferred_n,omitempty"`
	ActiveP50           *int       `json:"active_p50_s,omitempty"` // duration less waiting, among reports that sent wait_s
	WaitP50             *int       `json:"wait_p50_s,omitempty"`
	ThinMedians         []string   `json:"thin_medians,omitempty"` // medians from fewer than 3 reports or 2 senders
	CostUnknown         bool       `json:"cost_unknown,omitempty"` // set only when a budget was given
	Detail              *RowDetail `json:"detail,omitempty"`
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
	// Derived counts receipts by where the sender said the approach came from; "not_stated" is its own bucket, not "own".
	Derived map[string]int
	// Senders counts independent contributors across all rows, plus one for all keyless cards together.
	Senders  int
	Excluded map[string]int // reports given no weight at the caller's request, by kind
	// how many tags beyond the listed ones there are, and how many of those tie with the last one listed
	ApproachesLeft, PitfallsLeft tagCut
}

type tagCut struct{ Left, Tied int }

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
// contributor. Repository hashes are salted per machine: devices count as one repository only when they share a salt (ONDORIO_REPO_SALT).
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
	indep            map[string]bool    // repos (or devices without a repo) that reported
	devs             map[string]bool    // devices that reported
	contrib          map[string]float64 // weight added per repository
	devWeight        map[string]float64 // weight added per device
	costs, durs      []float64
	edits            []float64
	reuseN, reuseYes int
	newest           int64
	ages             []float64 // days since each attempt with a known outcome was recorded
	disputed         int
	snapshots        map[string]bool

	nvOK, imported, unknown, provisional int
	vsum                                 float64 // weight that is client-checked

	old, excluded, selfReport int
	inferred, waits, actives  []float64
	costBy, durBy, inferredBy map[string]bool       // senders behind each median
	devRaw                    map[string]float64    // weight per device before the limit
	parts                     map[string][2]float64 // weighted successes and weight per contributor, for resampling
	detail                    *RowDetail
}

func newAcc() *acc {
	return &acc{indep: map[string]bool{}, devs: map[string]bool{}, contrib: map[string]float64{}, devWeight: map[string]float64{}, snapshots: map[string]bool{},
		costBy: map[string]bool{}, durBy: map[string]bool{}, inferredBy: map[string]bool{}, devRaw: map[string]float64{}, parts: map[string][2]float64{}}
}

// aggOpts tunes aggregateWith. GroupBy is "" or "model" (one row per model) or "stack" (one row per stack token).
type aggOpts struct {
	GroupBy  string
	OwnOnly  bool      // one device's own reports (scope "me"): there is nobody to dominate, so only the per-repository cap applies
	HalfLife float64   // recency half-life in days; 0 turns decay off
	Now      time.Time // zero means time.Now()
	Exclude  string    // canonical exclude= list (see parseExclude)
	Detail   bool      // fill each row's detail block
	Resample bool      // widen each interval to cover resampling by contributor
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
	a := Agg{Receipts: len(rows), Derived: map[string]int{"own": 0, "ondorio": 0, "docs": 0, "other": 0, "not_stated": 0}}
	tried, won := map[string]int{}, map[string]int{}
	all, anonSenders := newPairSet(), 0
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	for i := range rows {
		r := &rows[i]
		a.Derived[firstNonEmpty(r.derived, "not_stated")]++
		score, w, ver := evaluate(r)
		excl := ""
		if w > 0 {
			excl = excludedAs(o.Exclude, r, score)
		}
		if excl != "" { // still counted as a report, never in the rate
			w, ver = 0, false
			if a.Excluded == nil {
				a.Excluded = map[string]int{}
			}
			a.Excluded[excl]++
		}
		ok := score >= 1
		selfOnly := w > 0 && decidedBy(r) == "self"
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
		if counts && fresh {
			all.add(r.indep, r.dev)
		}
		if r.anon && fresh {
			anonSenders++
		}
		for _, key := range keys {
			m := groups[key]
			if m == nil {
				m = newAcc()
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
			if excl != "" {
				m.excluded++
			} else if baseW == 0 {
				m.unknown++
			}
			if selfOnly {
				m.selfReport++
			}
			if r.disputed {
				m.disputed++
			}
			if o.GroupBy != "stack" {
				if d := snapshotDate(firstNonEmpty(r.raw, r.model)); d != "" {
					m.snapshots[d] = true
				}
			}
			if r.surv != nil && *r.surv && r.rewritten == nil {
				m.provisional++
			}
			kw := w
			// Neither one repository nor one device can dominate a tally. The device cap matters because the repository hash is
			// whatever the sender says: a new one per report must not buy a new allowance.
			room := contribCap - m.contrib[indepKey]
			if !o.OwnOnly {
				room = min(room, contribCap-m.devWeight[r.dev])
			}
			kw = max(min(kw, room), 0)
			m.contrib[indepKey] += kw
			m.devWeight[r.dev] += kw
			m.devRaw[r.dev] += w
			m.wsum += kw
			m.ssum += kw * score
			if kw > 0 {
				p := m.parts[indepKey]
				m.parts[indepKey] = [2]float64{p[0] + kw*score, p[1] + kw}
			}
			if o.Detail {
				if m.detail == nil {
					m.detail = newRowDetail()
				}
				m.detail.add(r, score, baseW, kw, age)
			}
			if ver {
				m.vsum += kw
			}
			if baseW > 0 { // a report with no known outcome is not newer evidence
				if r.ts > m.newest {
					m.newest = r.ts
				}
				m.ages = append(m.ages, age)
				if age > recMaxAgeDays {
					m.old++
				}
			}
			if counts && fresh {
				m.indep[r.indep] = true
				m.devs[r.dev] = true
			}
			if r.anon && fresh {
				m.anonN++
			}
			if r.cost > 0 {
				m.costs = append(m.costs, r.cost)
				m.costBy[r.dev] = true
			}
			if r.dur > 0 {
				if r.durSrc == "inferred" {
					m.inferred = append(m.inferred, float64(r.dur))
					m.inferredBy[r.dev] = true
				} else {
					m.durs = append(m.durs, float64(r.dur))
					m.durBy[r.dev] = true
				}
			}
			if r.wait != nil && r.dur > 0 && *r.wait <= r.dur {
				m.waits = append(m.waits, float64(*r.wait))
				m.actives = append(m.actives, float64(r.dur-*r.wait))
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
		reach := m.reach()
		if o.OwnOnly { // one sender by definition: the label follows the number of its reports
			reach = m.n
		}
		if o.Resample {
			blo, bhi := resampleInterval(name, m.parts)
			lo, hi = math.Min(lo, blo), math.Max(hi, bhi)
		}
		row := ModelRow{Success: r3(p), CILo: r3(lo), CIHi: r3(hi), N: m.n, EffectiveN: r3(m.wsum), NVerified: m.nv, NIndependent: m.contributors(), NAnonymous: m.anonN, NRepos: len(m.indep), NDevices: len(m.devs), NDisputed: m.disputed, Confidence: confidenceFor(reach, m.nv, m.n)}
		if len(m.snapshots) > 0 {
			for d := range m.snapshots {
				row.SnapshotDates = append(row.SnapshotDates, d)
			}
			sort.Strings(row.SnapshotDates)
			row.SnapshotDates = row.SnapshotDates[max(0, len(row.SnapshotDates)-10):]
		}
		if o.GroupBy == "stack" {
			row.Stack = name
		} else {
			row.Model = name
		}
		row.AsOf = time.Unix(m.newest, 0).UTC().Format("2006-01-02")
		row.MedianAgeD = int(median(m.ages))
		row.NVerifiedOK, row.NImported, row.NUnknown, row.NProvisional = m.nvOK, m.imported, m.unknown, m.provisional
		row.VerifiedShare = r3(m.vsum / m.wsum)
		row.Freshness = freshness(now.Unix() - m.newest)
		row.Confidence = agedConfidence(row.Confidence, row.Freshness)
		row.NSelfReport, row.NOld, row.NExcluded = m.selfReport, m.old, m.excluded
		// durations a sender or its client gave are kept apart from those the server inferred; the inferred ones stand in only alone
		durs, durBy := m.durs, m.durBy
		if len(durs) == 0 && len(m.inferred) > 0 {
			durs, durBy, row.DurationSource = m.inferred, m.inferredBy, "inferred"
		} else if len(m.inferred) > 0 {
			d := int(median(m.inferred))
			row.DurationInferredP50, row.DurationInferredN = &d, len(m.inferred)
		}
		row.CostN, row.DurationN = len(m.costs), len(durs)
		thin := func(values int, by map[string]bool) bool {
			return values < medianMinValues || !o.OwnOnly && len(by) < medianMinSenders
		}
		if len(m.costs) > 0 {
			c := r3(median(m.costs))
			row.CostP50 = &c
			if len(m.costs) >= medianMinValues {
				x := r3(p90(m.costs))
				row.CostP90 = &x
			}
			if thin(len(m.costs), m.costBy) {
				row.ThinMedians = append(row.ThinMedians, "cost")
				if excludes(o.Exclude, "thin_medians") {
					row.CostP50, row.CostP90 = nil, nil
				}
			}
		}
		if len(durs) > 0 {
			d := int(median(durs))
			row.DurationP50 = &d
			if len(durs) >= medianMinValues {
				x := int(p90(durs))
				row.DurationP90 = &x
			}
			if thin(len(durs), durBy) {
				row.ThinMedians = append(row.ThinMedians, "duration")
				if excludes(o.Exclude, "thin_medians") {
					row.DurationP50, row.DurationP90 = nil, nil
				}
			}
		}
		if len(m.waits) > 0 {
			act, wait := int(median(m.actives)), int(median(m.waits))
			row.ActiveP50, row.WaitP50 = &act, &wait
		}
		if m.detail != nil {
			if !o.OwnOnly {
				m.detail.TopSender = &shares{topShare(m.devRaw), topShare(m.devWeight)}
			}
			row.Detail = m.detail
		}
		if len(m.edits) > 0 {
			e := r3(median(m.edits))
			row.EditedP50, row.EditedN = &e, len(m.edits)
		}
		if m.reuseN > 0 {
			u := r3(float64(m.reuseYes) / float64(m.reuseN))
			row.ReuseRate, row.ReuseN = &u, m.reuseN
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
	a.Senders = all.count() + min(anonSenders, 1)
	if o.OwnOnly {
		a.Senders = min(1, len(rows))
	}
	a.Approaches, a.ApproachesLeft = topTags(tagInd[true], approachFor(variant), minN)
	a.Pitfalls, a.PitfallsLeft = topTags(tagInd[false], failuresFor(variant), minN)
	for i := range a.Approaches {
		a.Approaches[i].Attempts, a.Approaches[i].Succeeded = tried[a.Approaches[i].Tag], won[a.Approaches[i].Tag]
	}
	return a
}

// senders is how many senders a row's reports can be shown to come from. Keyless cards could all be one person's.
func (m *ModelRow) senders() int { return m.NIndependent + min(m.NAnonymous, 1) }

// pickRecommended names a model only when it is clearly ahead: among the models within budget, the top one's interval must sit entirely
// above the runner-up's. Otherwise there is no recommendation, and the note says why. It also flags each model against the budget.
// minSenders is recMinSenders, or 0 for one device's own history. A model with no reported cost cannot be shown to fit a budget, so it
// is left out unless includeUnknown is given.
func pickRecommended(models []ModelRow, budget float64, minSenders int, includeUnknown ...bool) (rec any, note string) {
	known := func(m *ModelRow) int { return m.N - m.NUnknown - m.NExcluded }
	var cand []*ModelRow
	for i := range models {
		m := &models[i]
		if budget > 0 {
			if m.CostP50 == nil {
				m.CostUnknown = true
				if len(includeUnknown) == 0 || !includeUnknown[0] {
					continue
				}
			} else {
				ok := *m.CostP50 <= budget
				m.WithinBudget = &ok
				if !ok {
					continue
				}
			}
		}
		cand = append(cand, m)
	}
	switch {
	case len(cand) == 0:
		return nil, "no model with enough evidence has a known cost within the budget"
	case known(cand[0])-cand[0].NOld < recMinReports:
		old := ""
		if cand[0].NOld > 0 {
			old = fmt.Sprintf(" (%d older than %d days do not count)", cand[0].NOld, recMaxAgeDays)
		}
		return nil, fmt.Sprintf("the leading model has %d known of %d reports%s, fewer than %d reports with a known outcome, too few to recommend it", known(cand[0]), cand[0].N, old, recMinReports)
	case cand[0].senders() < minSenders:
		return nil, fmt.Sprintf("the leading model's reports come from fewer than %d senders, so it is not recommended", minSenders)
	case len(cand) == 1 && cand[0].Success <= 0.5:
		// nothing to compare it with, so it must at least succeed more often than not
		return nil, "only one model has results, and it has not succeeded more often than not, so it is not recommended"
	}
	// the runner-up always has to be beaten; further models only once they have enough reports to mean something
	for i, m := range cand[1:] {
		if (i == 0 || known(m) >= recMinReports) && cand[0].CILo <= m.CIHi {
			return nil, "no clear winner yet: the confidence intervals of the top models overlap, so more reports are needed before one is recommended"
		}
	}
	switch {
	case cand[0].CostUnknown:
		return cand[0].Model, "its cost is not reported, so it may not fit the budget"
	case len(cand) == 1 && len(models) > 1:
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

// topTags returns the five most reported tags, and how many more there are.
func topTags(src map[string]*pairSet, desc map[string]string, minN int) (top []TagRow, cut tagCut) {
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
		cut.Left = len(out) - 5
		for _, t := range out[5:] {
			if t.N == out[4].N {
				cut.Tied++
			}
		}
		out = out[:5]
	}
	return out, cut
}
