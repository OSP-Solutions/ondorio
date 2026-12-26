package main

import (
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestClientCannotChooseItsAddress(t *testing.T) {
	s := &Server{}
	s.cfg.TrustProxy = true
	r, _ := http.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5000"
	r.Header.Set("CF-Connecting-IP", "1.1.1.1")
	r.Header.Add("X-Forwarded-For", "2.2.2.2, 3.3.3.3")
	if got := s.ip(r); got != "3.3.3.3" {
		t.Errorf("ip = %q, want the entry our proxy wrote", got)
	}
}

func TestNestedUnknownFieldsAreDropped(t *testing.T) {
	var c Card
	ignored, err := lenientJSON([]byte(`{"model":"m","tokens":{"in":1,"reasoning":2},"scope":{"loc":"1-19","nope":{"a":1}},"project":"x"}`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"project", "scope.nope", "tokens.reasoning"}; !slices.Equal(ignored, want) {
		t.Errorf("ignored = %v, want %v", ignored, want)
	}
	if c.Model != "m" || c.Tokens.In != 1 || c.Scope.LOC != "1-19" {
		t.Errorf("known fields lost: %+v", c)
	}
}

func TestDotNetStackAndCachedTokens(t *testing.T) {
	ts, s := testServer(t, 1)
	code, body := call(t, "POST", ts.URL+"/v1/receipts", "", `{"variant":"code","task_type":"bugfix","model":"claude-sonnet-5-5","harness":"claude-code","self_outcome":"success","stack":[".NET"],"tokens":{"in":1,"out":2,"cached":7}}`)
	if code != 201 {
		t.Fatalf("receipt: %d %v", code, body)
	}
	var stack string
	var cached int
	if err := s.st.db.QueryRow(`SELECT token, tok_cached FROM receipt_stack JOIN receipt ON receipt.id=receipt_id`).Scan(&stack, &cached); err != nil || stack != "dotnet" || cached != 7 {
		t.Errorf("stack %q cached %d err %v", stack, cached, err)
	}
}

func TestScoringChoices(t *testing.T) {
	yes, no := true, false
	for name, c := range map[string]struct {
		r    recRow
		want bool
	}{
		"accepted, not reused":      {recRow{accepted: &yes, reused: &no}, true},
		"only not reused":           {recRow{reused: &no}, false},
		"survived but CI failed":    {recRow{surv: &yes, ci: &no}, false},
		"CI passed, PR not merged":  {recRow{ci: &yes, pr: &no}, false},
		"CI passed, merge unknown":  {recRow{ci: &yes}, true},
		"partial stays not-success": {recRow{self: "partial"}, false},
	} {
		if got, _, _ := evaluate(&c.r); (got == 1) != c.want {
			t.Errorf("%s: success = %v, want %v", name, got, c.want)
		}
	}
}

func TestUnknownCostIsNotWithinABudget(t *testing.T) {
	cost := 0.5
	rec, _ := pickRecommended([]ModelRow{{Model: "unpriced", Success: 1, CILo: 0.9, CIHi: 1}, {Model: "priced", N: 3, Success: 1, CILo: 0.5, CIHi: 1, CostP50: &cost}}, 1, 0)
	if rec != "priced" {
		t.Errorf("recommended %v, want priced", rec)
	}
}

func TestIntakeChoices(t *testing.T) {
	ts, s := testServer(t, 1)
	code, body := call(t, "POST", ts.URL+"/v1/receipts", "", `{"variant":"code","task_type":"bugfix","model":"claude-sonnet-5-5-20250929","harness":"claude-code","self_outcome":"success","approach":["invented-tag"],"approach_note":"see https://example.com"}`)
	if code != 201 || body["dropped_tags"] == nil {
		t.Fatalf("receipt: %d %v", code, body)
	}
	var model, size, note, status, approach string
	if err := s.st.db.QueryRow(`SELECT model, size, note, status, approach FROM receipt`).Scan(&model, &size, &note, &status, &approach); err != nil {
		t.Fatal(err)
	}
	if model != "claude-sonnet-5-5" || size != "" || note != "" || status != "ok" || approach == `["invented-tag"]` {
		t.Errorf("stored model=%q size=%q note=%q status=%q approach=%s", model, size, note, status, approach)
	}
	if ct, _ := s.st.categories(1); len(ct) != 0 {
		t.Errorf("a keyless card counted as a contributor: %v", ct)
	}
}

func TestOneNarrowReportDoesNotHideABroaderPool(t *testing.T) {
	ts, _ := testServer(t, 1)
	post := func(stack string, i int) {
		body := fmt.Sprintf(`{"variant":"code","task_type":"bugfix","model":"claude-sonnet-5-5","harness":"claude-code","self_outcome":"success","stack":["%s"],"duration_s":%d}`, stack, 60+i)
		if code, m := call(t, "POST", ts.URL+"/v1/receipts", "", body); code != 201 {
			t.Fatalf("receipt: %d %v", code, m)
		}
	}
	level := func() any {
		_, m := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix&stack=rust", "", "")
		return m["match"].(map[string]any)["level"]
	}
	for i := range 3 {
		post("go", i)
	}
	post("rust", 0)
	if got := level(); got != "task" {
		t.Errorf("one rust report: level %v, want task", got)
	}
	post("rust", 1)
	post("rust", 2)
	if got := level(); got != "task+stack" {
		t.Errorf("three rust reports: level %v, want task+stack", got)
	}
}

func TestReportedCommitCounts(t *testing.T) {
	yes, no := true, false
	for name, c := range map[string]struct {
		r        recRow
		score, w float64
	}{
		"agent yes":                  {recRow{self: "unknown", committed: &yes}, 1, wAgent},
		"agent no weighs the same":   {recRow{self: "unknown", committed: &no}, 0, wAgent},
		"commit alone not verified":  {recRow{self: "success", committed: &yes, client: true}, 1, wAgent},
		"self fail stands":           {recRow{self: "fail", committed: &yes}, 0, wSelf},
		"unmerged is not a success":  {recRow{self: "unknown", committed: &yes, pr: &no}, 0, 0},
		"imported commit is not one": {recRow{self: "unknown", committed: &yes, client: true, imported: true}, 0, 0},
	} {
		if score, w, ver := evaluate(&c.r); score != c.score || w != c.w || ver {
			t.Errorf("%s: score %v weight %v verified %v", name, score, w, ver)
		}
	}
}

func TestTryFormLightEditsAreNotAFailure(t *testing.T) {
	js, err := os.ReadFile("site/try.js")
	if err != nil || !strings.Contains(string(js), `used === "edited") sig.edited = 0.25`) {
		t.Fatalf("try.js must send light edits below the failure line: %v", err)
	}
	yes, light := true, 0.25
	if score, _, _ := evaluate(&recRow{accepted: &yes, edited: &light}); score != 1 {
		t.Errorf("light edits scored %v", score)
	}
}

func TestCodeReportsIgnoreNormalModeSignals(t *testing.T) {
	ts, s := testServer(t, 1)
	code, body := call(t, "POST", ts.URL+"/v1/receipts", "", `{"variant":"code","task_type":"bugfix","model":"mm","harness":"h1","self_outcome":"unknown"}`)
	if code != 201 {
		t.Fatalf("receipt: %d %v", code, body)
	}
	o := fmt.Sprintf(`{"receipt_id":%q,"receipt_token":%q,"ci_passed":false,"accepted":true,"reused":true,"edited":0}`, body["receipt_id"], body["receipt_token"])
	if code, m := call(t, "POST", ts.URL+"/v1/outcomes", "", o); code != 201 {
		t.Fatalf("outcome: %d %v", code, m)
	}
	rows, err := s.st.rows(filter{variant: "code", task: "bugfix"})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %v %v", rows, err)
	}
	if score, _, _ := evaluate(&rows[0]); score != 0 || rows[0].reused != nil {
		t.Errorf("score %v reused %v", score, rows[0].reused)
	}
}

func TestSignalsAreRankedOneByOne(t *testing.T) {
	ts, s := testServer(t, 1)
	_, r := call(t, "POST", ts.URL+"/v1/receipts", "", `{"variant":"normal","task_type":"writing","model":"mm","harness":"h1","self_outcome":"unknown"}`)
	id := r["receipt_id"].(string)
	yes, no, heavy := true, false, 0.9
	for _, o := range []OutcomeReq{{Source: "agent", Reused: &yes}, {Source: "human", Accepted: &yes}, {Source: "agent", Accepted: &no, Edited: &heavy}} {
		if err := s.st.insertOutcome(id, 1, &o); err != nil {
			t.Fatal(err)
		}
	}
	check := func() {
		rows, err := s.st.rows(filter{variant: "normal", task: "writing"})
		if err != nil || len(rows) != 1 || rows[0].reused == nil || !*rows[0].reused {
			t.Fatalf("the rating wiped the agent's reuse report: %+v %v", rows, err)
		}
		// the rating decides: the agent's later "rewrote it" cannot overturn it
		if score, w, _ := evaluate(&rows[0]); score != 1 || w != wHuman {
			t.Errorf("score %v weight %v", score, w)
		}
	}
	check()
	// a row from before per-signal sources is rebuilt from the history
	if _, err := s.st.db.Exec(`UPDATE receipt_latest SET reused=NULL, by_client=NULL, by_human=NULL`); err != nil {
		t.Fatal(err)
	}
	if err := backfillLatest(s.st.db); err != nil {
		t.Fatal(err)
	}
	check()
	// a git check cannot be overturned by a weaker failed-CI claim, and a weaker signal does not borrow its weight
	if score, w, ver := evaluate(&recRow{surv: &yes, ci: &no, client: true, byClient: bSurv}); score != 1 || w != wVerified || !ver {
		t.Errorf("git check overturned: %v %v %v", score, w, ver)
	}
	if _, w, ver := evaluate(&recRow{committed: &yes, ci: &yes, client: true, byClient: bCommitted}); w != wAgent || ver {
		t.Errorf("borrowed weight: %v %v", w, ver)
	}
}
