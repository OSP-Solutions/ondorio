package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// scoringMarks ties each rulesVersion to how the rules under it score a fixed set of reports.
var scoringMarks = map[string]string{"2026-12-26": "a8a488ac0722669d"}

// A kept answer is told apart from a later one by rules_version, so a change in scoring must come with a new one. When this
// fails: raise rulesVersion in agg.go (if today's is not already newer than the released one) and record the new mark here.
func TestScoringChangesNeedANewRulesVersion(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tri := []*bool{nil, new(bool), new(bool)}
	*tri[2] = true
	half := []*float64{nil, new(float64), new(float64)}
	*half[2] = 0.5
	var b strings.Builder
	fmt.Fprintln(&b, wVerified, wAgent, wSelf, wHuman, wLate, anonWeight, halfLifeDays, contribCap, recMinReports, recMinSenders,
		recMaxAgeDays, repNewDevice, repRampDays, badShare, repBadFactor)
	for _, self := range []string{"success", "partial", "fail", "unknown"} {
		for _, co := range tri {
			for _, ci := range tri {
				for _, pr := range tri {
					for _, sv := range tri {
						for _, rw := range half {
							for _, mask := range []uint8{0, 0xff} {
								s, w, v := evaluate(&recRow{self: self, committed: co, ci: ci, pr: pr, surv: sv, rewritten: rw, byClient: mask})
								fmt.Fprint(&b, s, w, v, ";")
							}
						}
					}
				}
			}
		}
		for _, acc := range tri {
			for _, ed := range half {
				for _, re := range tri {
					for _, src := range [][3]uint8{{0, 0, 0}, {0, 0xff, 0}, {0, 0, 0xff}} {
						s, w, v := evaluate(&recRow{self: self, accepted: acc, edited: ed, reused: re, byHuman: src[1], byLate: src[2]})
						fmt.Fprint(&b, s, w, v, ";")
					}
				}
			}
		}
	}
	var rows []recRow
	for i := range 12 {
		rows = append(rows, recRow{dev: fmt.Sprint("d", i%3), indep: fmt.Sprint("r", i%2), model: fmt.Sprint("m", i%2), self: []string{"success", "fail", "partial"}[i%3],
			derived: []string{"", "ondorio"}[i/8], ts: now.Add(-time.Duration(i*17) * 24 * time.Hour).Unix()})
	}
	a := aggregateWith(rows, 1, variantCode, func(string) (float64, bool) { return 1, true }, aggOpts{HalfLife: halfLifeDays, Now: now})
	for _, m := range a.Models {
		fmt.Fprint(&b, m.Model, m.Success, m.CILo, m.CIHi, m.EffectiveN, m.NIndependent, m.NOld, m.Confidence, ";")
	}
	rec, _ := pickRecommended(a.Models, 0, recMinSenders)
	fmt.Fprint(&b, rec)
	h := sha256.Sum256([]byte(b.String()))
	if got := hex.EncodeToString(h[:8]); scoringMarks[rulesVersion] != got {
		t.Fatalf("scoring under rules_version %s now gives %s, recorded %q", rulesVersion, got, scoringMarks[rulesVersion])
	}
}

func oneDevice(string) (float64, bool) { return 1, true }

func TestOldReportsAndStaleRows(t *testing.T) {
	now := time.Now()
	old := now.Add(-200 * 24 * time.Hour).Unix()
	var rows []recRow
	for i := range 12 {
		rows = append(rows, recRow{dev: fmt.Sprint("d", i), indep: fmt.Sprint("r", i), model: "mm", self: "success", ts: old})
	}
	m := aggregate(rows, 1, variantCode, oneDevice).Models[0]
	if m.NOld != 12 || m.Freshness != "stale" || m.Confidence != "low" { // twelve contributors would be medium
		t.Fatalf("%+v", m)
	}
	if rec, why := pickRecommended([]ModelRow{m}, 0, recMinSenders); rec != nil || !strings.Contains(why, "older than 180 days") {
		t.Fatal(rec, why)
	}
}

func TestExclusionsKeepReportsInTheCounts(t *testing.T) {
	yes := true
	ts := time.Now().Unix()
	rows := []recRow{
		{dev: "a", indep: "a", model: "mm", self: "success", ts: ts, imported: true},
		{dev: "b", indep: "b", model: "mm", self: "success", ts: ts, surv: &yes, client: true},
		{dev: "c", indep: "c", model: "mm", self: "fail", ts: ts},
		{dev: "d", indep: "d", model: "mm", self: "fail", ts: ts, ci: &yes, client: true},
	}
	run := func(x string) (Agg, ModelRow) {
		a := aggregateWith(rows, 1, variantCode, oneDevice, aggOpts{Exclude: x, Detail: true})
		return a, a.Models[0]
	}
	a, m := run("")
	if m.N != 4 || m.NSelfReport != 2 || m.NProvisional != 1 || a.Excluded != nil {
		t.Fatalf("%+v", m)
	}
	if d := m.Detail; d.Graded != 4 || d.DecidedBy["git"] != 2 || d.DecidedBy["self"] != 2 || d.Outcomes["fail"] != 1 || d.Pending != 1 || d.TopSender == nil {
		t.Fatalf("%+v", d)
	}
	a, m = run("imported,provisional,self_report")
	if m.N != 4 || m.NExcluded != 3 || m.NUnknown != 0 || m.Success != 1 || a.Excluded["imported"] != 1 || a.Excluded["provisional"] != 1 || a.Excluded["self_report"] != 1 {
		t.Fatalf("%+v %v", m, a.Excluded)
	}
}

func TestDurationsSplitAndThinMedians(t *testing.T) {
	wait, ts := 40, time.Now().Unix()
	rows := []recRow{
		{dev: "a", indep: "a", model: "mm", self: "success", ts: ts, dur: 100, durSrc: "reported", wait: &wait, cost: 1},
		{dev: "a", indep: "a", model: "mm", self: "success", ts: ts, dur: 5000, durSrc: "inferred"},
		{dev: "b", indep: "b", model: "mm", self: "success", ts: ts, dur: 200, durSrc: "measured"},
		{dev: "b", indep: "b", model: "mm", self: "success", ts: ts, dur: 300, durSrc: "measured"},
	}
	m := aggregate(rows, 1, variantCode, oneDevice).Models[0]
	if *m.DurationP50 != 200 || *m.DurationP90 != 300 || m.DurationN != 3 || *m.DurationInferredP50 != 5000 || m.DurationInferredN != 1 ||
		*m.ActiveP50 != 60 || *m.WaitP50 != 40 || strings.Join(m.ThinMedians, ",") != "cost" || m.CostP50 == nil || m.DurationSource != "" {
		t.Fatalf("%s", str(m))
	}
	m = aggregateWith(rows, 1, variantCode, oneDevice, aggOpts{Exclude: "thin_medians"}).Models[0]
	if m.CostP50 != nil || m.DurationP50 == nil {
		t.Fatalf("%s", str(m))
	}
	m = aggregate(rows[1:2], 1, variantCode, oneDevice).Models[0]
	if *m.DurationP50 != 5000 || m.DurationSource != "inferred" || m.DurationInferredP50 != nil {
		t.Fatalf("%s", str(m))
	}
}

func TestUnknownCostUnderBudget(t *testing.T) {
	cheap := 1.0
	models := func() []ModelRow {
		return []ModelRow{{Model: "nocost", N: 9, Success: 1, CILo: .7, CIHi: 1, NIndependent: 3},
			{Model: "cheap", N: 9, Success: .3, CILo: .1, CIHi: .6, NIndependent: 3, CostP50: &cheap}}
	}
	m := models()
	pickRecommended(m, 2, recMinSenders)
	if !m[0].CostUnknown || str(budgetCounts(2, m, false)) != `{"over":0,"unknown_cost":1,"usd":2}` {
		t.Fatalf("%s %v", str(m), budgetCounts(2, m, false))
	}
	if rec, why := pickRecommended(models(), 2, recMinSenders, true); rec != "nocost" || !strings.Contains(why, "may not fit") {
		t.Fatal(rec, why)
	}
}

func TestResampledIntervalFollowsContributors(t *testing.T) {
	parts := map[string][2]float64{"one": {3, 3}, "two": {0, 1}}
	lo, hi := resampleInterval("mm", parts)
	if lo != 0 || hi != 1 {
		t.Fatal(lo, hi)
	}
	if lo2, hi2 := resampleInterval("mm", parts); lo2 != lo || hi2 != hi {
		t.Fatal("the same data must give the same range")
	}
}

func TestAnswerOptionsAndBlocks(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	send := func(key, model, task, extra string) map[string]any {
		code, m := call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"`+task+`","model":"`+model+`","harness":"hh"`+extra+`}`)
		if code != 201 {
			t.Fatalf("%d %v", code, m)
		}
		return m
	}
	a, b := register(t, ts.URL), register(t, ts.URL)
	// "other-model" has two keyed senders, on bugfix only
	send(a, "other-model", "bugfix", `,"self_outcome":"success"`)
	first := send(b, "other-model", "bugfix", `,"self_outcome":"fail","stack":["unknown"]`)
	if c, _ := first["comparison"].(map[string]any); c == nil || c["task_reports"].(float64) != 2 || c["your_model"] == nil || c["top_other"] != nil {
		t.Fatalf("comparison: %v", first["comparison"])
	}
	for _, k := range []string{a, b, a} {
		m := send(k, "mm", "refactor", `,"self_outcome":"success","stack":["go"]`)
		send(k, "mm", "refactor", `,"self_outcome":"success","size":"S","stack":["go"]`)
		if _, out := call(t, "POST", ts.URL+"/v1/outcomes", k, `{"receipt_id":"`+m["receipt_id"].(string)+`","source":"client","ci_passed":true}`); out["ok"] != true {
			t.Fatal(out)
		}
	}
	var missing, stacks int
	s.st.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE stack_state='missing' AND size_state='missing'`).Scan(&missing)
	s.st.db.QueryRow(`SELECT COUNT(*) FROM receipt_stack WHERE token='unknown'`).Scan(&stacks)
	if missing != 2 || stacks != 0 {
		t.Fatal(missing, stacks)
	}
	get := func(q string) map[string]any {
		code, m, _ := getJSON(t, ts.URL+"/v1/preflight?variant=code&task_type=refactor"+q)
		if code != 200 {
			t.Fatalf("%s: %d %v", q, code, m)
		}
		return m
	}
	m := get("")
	r, _ := m["recommendation"].(map[string]any)
	if m["recommended"] != "mm" || r == nil || r["senders"].(float64) != 2 || r["single_source"] != nil || !strings.HasSuffix(r["text"].(string), "known of 6 reports") {
		t.Fatalf("%s", str(m))
	}
	smp := m["sample"].(map[string]any)
	if smp["senders"].(float64) != 2 || m["computed_at"] == nil || len(m["data_digest"].(string)) != 12 || m["success_means"] == nil ||
		str(m["untested_models"]) != `["other-model"]` || m["exclude"] != nil || strings.Contains(str(m), `"detail"`) {
		t.Fatalf("%s", str(m))
	}
	m = get("&recommend=checked&detail=1&exclude=self_report")
	r, _ = m["recommendation"].(map[string]any)
	if r == nil || r["tier"] != "git_checked" || r["reports"].(float64) != 3 || str(m["sample"].(map[string]any)["excluded"]) != `{"self_report":3}` ||
		!strings.Contains(str(m["models"]), `"decided_by":{"git":3}`) {
		t.Fatalf("%s", str(m))
	}
	// a narrower match that is too thin is named, with what the answer leaves out
	m = get("&stack=go&size=M")
	match := m["match"].(map[string]any)
	if str(match["dropped"]) != `["scope"]` || match["narrower"] != nil {
		t.Fatal(str(match))
	}
	send(a, "mm", "refactor", `,"self_outcome":"success","size":"M"`)
	m = get("&size=M&stack=go")
	match = m["match"].(map[string]any)
	if str(match["narrower"]) != `{"level":"task+scope","reports":1}` {
		t.Fatal(str(match))
	}
	for _, q := range []string{"&exclude=nope", "&recommend=nope"} {
		if code, _, _ := getJSON(t, ts.URL+"/v1/preflight?task_type=refactor"+q); code != 400 {
			t.Fatal(q, code)
		}
	}
	_, lb, _ := getJSON(t, ts.URL+"/v1/leaderboard?variant=code&task_type=refactor&exclude=self_report&detail=1")
	if lb["computed_at"] == nil || !strings.Contains(str(lb["models"]), `"n_excluded":4`) {
		t.Fatal(str(lb))
	}
	_, me := call(t, "GET", ts.URL+"/v1/me", a, "")
	sum := me["summary"].(map[string]any)
	if sum["weight_before_cap"].(float64) <= 0 || sum["weight_after_cap"].(float64) > sum["weight_before_cap"].(float64) {
		t.Fatal(sum)
	}
	_, mine := call(t, "GET", ts.URL+"/v1/preflight?task_type=refactor&variant=code&scope=me", a, "")
	if mine["confidence_label"] != "self:"+mine["confidence"].(string) || mine["untested_models"] != nil {
		t.Fatal(str(mine))
	}
	rep := s.buildProduct(url.Values{})
	for k, want := range map[string]string{"other_share": `"other_pct":0`, "bursts": `"keyless":[]`, "data_quality": `"stack_missing":3`, "backlog": `"checks_overdue":0`} {
		if !strings.Contains(str(rep[k]), want) {
			t.Fatalf("admin %s: %s", k, str(rep[k]))
		}
	}
}

func TestRegistrationsPerAddressPerDay(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	s.regDay = newLimiter(regPerAddrDay/86400.0, regPerAddrDay)
	for range regPerAddrDay {
		register(t, ts.URL)
	}
	if code, m := call(t, "POST", ts.URL+"/v1/devices", "", ""); code != 429 || !strings.Contains(m["error"].(string), "without a key") {
		t.Fatal(code, m)
	}
}
