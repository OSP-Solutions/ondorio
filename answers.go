package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
)

// What a preflight or leaderboard answer can be asked to do differently, and the small blocks added to answers. The defaults
// never change what is counted: every option here is chosen by the caller.

const (
	// recMaxAgeDays is how old a report may be and still count toward the reports a recommendation needs.
	recMaxAgeDays = 180
	// A median from fewer values or senders than this is marked in thin_medians.
	medianMinValues  = 3
	medianMinSenders = 2
	untestedMax      = 5
)

// excludeKinds are the values of exclude=. The first three keep a report in the counts but give it no weight in the rate;
// thin_medians leaves out medians that rest on too little.
var excludeKinds = []string{"imported", "provisional", "self_report", "thin_medians"}

// parseExclude checks the list and returns it in one canonical spelling, so equal requests share a cache entry.
func parseExclude(raw []string) (string, *apiErr) {
	var out []string
	for _, v := range raw {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			continue
		}
		if !in(excludeKinds, v) {
			return "", bad("exclude values must be from %v", excludeKinds)
		}
		if !in(out, v) {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ","), nil
}

func parseRecommend(v string) (string, *apiErr) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "all":
		return "", nil
	case "checked":
		return "checked", nil
	}
	return "", bad("recommend must be all or checked")
}

func flag(v string) bool { return v == "1" || strings.EqualFold(v, "true") }

func excludes(list, kind string) bool { return list != "" && in(strings.Split(list, ","), kind) }

// decidedBy names the evidence evaluate scores a report by: git, rating, late_rating, agent or self; "" when nothing decides.
func decidedBy(r *recRow) string {
	_, w, verified := evaluate(r)
	switch {
	case w == 0:
		return ""
	case verified:
		return "git"
	}
	if _, ok := verdict(*r); !ok { // no outcome signal decides: a reported commit, or the bare self-report
		if w == wAgent {
			return "agent"
		}
		return "self"
	}
	client, human := r.byClient, r.byHuman
	if r.client && client == 0 {
		client = 0xff
	}
	if r.human && human == 0 {
		human = 0xff
	}
	if human != 0 {
		if _, ok := verdict(r.only(client | human)); ok {
			return "rating"
		}
	}
	if w == wLate {
		return "late_rating"
	}
	return "agent"
}

// excludedAs says which asked-for exclusion takes a weighted report out of the rate, or "".
func excludedAs(list string, r *recRow, score float64) string {
	switch {
	case list == "":
		return ""
	case excludes(list, "imported") && r.imported:
		return "imported"
	case excludes(list, "provisional") && score >= 1 && r.surv != nil && *r.surv && r.rewritten == nil:
		return "provisional"
	case excludes(list, "self_report") && decidedBy(r) == "self":
		return "self_report"
	}
	return ""
}

// agedConfidence lowers the label one step when even the newest report is stale.
func agedConfidence(conf, fresh string) string {
	if fresh != "stale" {
		return conf
	}
	switch conf {
	case "high":
		return "medium"
	case "medium":
		return "low"
	}
	return conf
}

// resampleInterval is the 95% range of the success rate when whole contributors are drawn with replacement, so many reports from
// one contributor do not narrow it. parts holds each contributor's weighted successes and weight. The draw is seeded by the row's
// name: the same data gives the same answer.
func resampleInterval(name string, parts map[string][2]float64) (lo, hi float64) {
	keys := keysOf(parts)
	if len(keys) == 0 {
		return 0, 1
	}
	h := fnv.New64a()
	h.Write([]byte(name))
	rng := rand.New(rand.NewPCG(h.Sum64(), 1))
	const draws = 1000
	rates := make([]float64, 0, draws)
	for range draws {
		var s, w float64
		for range keys {
			p := parts[keys[rng.IntN(len(keys))]]
			s, w = s+p[0], w+p[1]
		}
		if w > 0 {
			rates = append(rates, s/w)
		}
	}
	if len(rates) == 0 {
		return 0, 1
	}
	sort.Float64s(rates)
	return rates[len(rates)*25/1000], rates[len(rates)*975/1000]
}

// p90 is the nearest-rank 90th percentile; v must be sorted.
func p90(v []float64) float64 { return v[int(math.Ceil(0.9*float64(len(v))))-1] }

// RowDetail is what stands behind a row, in counts. Sent only with detail=1.
type RowDetail struct {
	Graded      int            `json:"graded"`                 // reports with an outcome that entered the rate
	Outcomes    map[string]int `json:"outcomes,omitempty"`     // success, partial, fail among the graded
	DecidedBy   map[string]int `json:"decided_by,omitempty"`   // which evidence scored them: git, rating, late_rating, agent, self
	CommitMatch map[string]int `json:"commit_match,omitempty"` // how the client tied the commit to the task
	Age         map[string]int `json:"age,omitempty"`          // graded reports: fresh (14 days), aging (60 days), stale
	OverCap     int            `json:"over_cap,omitempty"`     // added no weight: the contributor's limit was already full
	Pending     int            `json:"pending,omitempty"`      // live reports with no outcome reported after the card
	// the largest sender's share of the weight, before and after the per-contributor limit
	TopSender *shares `json:"top_sender_share,omitempty"`
}

type shares struct {
	Raw    float64 `json:"raw"`
	Capped float64 `json:"capped"`
}

func newRowDetail() *RowDetail {
	return &RowDetail{Outcomes: map[string]int{}, DecidedBy: map[string]int{}, CommitMatch: map[string]int{}, Age: map[string]int{}}
}

func (d *RowDetail) add(r *recRow, score float64, baseW, kw, age float64) {
	if r.match != "" {
		d.CommitMatch[r.match]++
	}
	if !r.imported && r.committed == nil && r.ci == nil && r.pr == nil && r.surv == nil && r.accepted == nil && r.edited == nil && r.reused == nil {
		d.Pending++
	}
	if baseW == 0 {
		return
	}
	d.Graded++
	switch {
	case score >= 1:
		d.Outcomes["success"]++
	case score > 0:
		d.Outcomes["partial"]++
	default:
		d.Outcomes["fail"]++
	}
	d.DecidedBy[decidedBy(r)]++
	d.Age[freshness(int64(age*86400))]++
	if kw <= 0 {
		d.OverCap++
	}
}

func topShare(by map[string]float64) float64 {
	var sum, top float64
	for _, k := range keysOf(by) {
		sum += by[k]
		top = max(top, by[k])
	}
	if sum <= 0 {
		return 0
	}
	return r3(top / sum)
}

// recommendation puts the recommended model and what it rests on in one place.
func recommendation(rec any, models []ModelRow, own bool) map[string]any {
	for _, m := range models {
		if m.Model != rec {
			continue
		}
		known, senders := m.N-m.NUnknown-m.NExcluded, m.senders()
		if own {
			senders = 1
		}
		out := map[string]any{"model": m.Model, "success": m.Success, "ci_lo": m.CILo, "ci_hi": m.CIHi, "effective_n": m.EffectiveN,
			"known": known, "reports": m.N, "senders": senders, "text": fmt.Sprintf("%d known of %d reports", known, m.N)}
		if senders < 2 {
			out["single_source"] = true
		}
		return out
	}
	return nil
}

// budgetCounts says how the budget treated the models.
func budgetCounts(usd float64, models []ModelRow, includeUnknown bool) map[string]any {
	over, unknown := 0, 0
	for _, m := range models {
		switch {
		case m.CostUnknown:
			unknown++
		case m.WithinBudget != nil && !*m.WithinBudget:
			over++
		}
	}
	out := map[string]any{"usd": usd, "over": over, "unknown_cost": unknown}
	if includeUnknown {
		out["unknown_cost_included"] = true
	}
	return out
}

// successMeans states what the success figures count, since they describe a short window.
func successMeans(variant string) string {
	if variant == variantGeneral {
		return "the output was used and less than half changed by hand (once); reuse_rate is separate: the share used again later"
	}
	return "CI passed or merged, and once git-checked, still on the branch after 7 days and mostly not rewritten; otherwise as reported. Not a longer-term guarantee"
}

// dataDigest changes when the reports behind an answer, or what they say, change; time passing does not change it.
func dataDigest(rows []recRow) string {
	keys := make([]string, len(rows))
	for i := range rows {
		score, w, _ := evaluate(&rows[i])
		keys[i] = fmt.Sprintf("%s|%v|%v|%v|%d", rows[i].id, score, w, rows[i].cost, rows[i].dur)
	}
	sort.Strings(keys)
	h := sha256.Sum256([]byte(rulesVersion + "\n" + strings.Join(keys, "\n")))
	return hex.EncodeToString(h[:6])
}

// untestedModels lists models that at least two keyed senders have reported on other work of this variant but that have no report
// for this task type.
func (s *Store) untestedModels(variant, task string) []string {
	rs, err := s.db.Query(`SELECT r.model FROM receipt r WHERE r.status='ok' AND r.variant=?1 AND r.model NOT IN
		(SELECT model FROM receipt WHERE status='ok' AND variant=?1 AND task_type=?2)
		GROUP BY r.model HAVING `+contributorsSQL+`>=2 ORDER BY `+contributorsSQL+` DESC, r.model LIMIT 50`, variant, task)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var m string
		if rs.Scan(&m) == nil && len(out) < untestedMax && !in(out, canonModel(m)) {
			out = append(out, canonModel(m))
		}
	}
	return out
}

// comparison tells a sender where its model stands among the reports for the same task type. It is nil when there is nothing
// besides the sender's own report.
func (s *Server) comparison(c *Card) map[string]any {
	v, e := s.doLeaderboard(lbQuery{Variant: c.Variant, Task: c.TaskType, Period: "all"})
	if e != nil {
		return nil
	}
	m, _ := v.(map[string]any)
	models, _ := m["models"].([]ModelRow)
	smp, _ := m["sample"].(map[string]any)
	n, _ := smp["receipts"].(int)
	if n < 2 {
		return nil
	}
	brief := func(r ModelRow) map[string]any {
		return map[string]any{"model": r.Model, "success": r.Success, "ci_lo": r.CILo, "ci_hi": r.CIHi, "n": r.N}
	}
	out := map[string]any{"task_reports": n}
	other := false
	for _, r := range models {
		switch {
		case r.Model == c.Model:
			out["your_model"] = brief(r)
		case !other: // rows are ranked, so the first is the leading one
			out["top_other"], other = brief(r), true
		}
	}
	return out
}
