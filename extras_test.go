package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func str(v any) string { b, _ := json.Marshal(v); return string(b) }

const plain = `"task_type":"bugfix","model":"mm","harness":"hh","self_outcome":"success"`

func TestExtraFieldsAreCheckedStoredAndNeverRejectACard(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	code, m := call(t, "POST", ts.URL+"/v1/receipts", key, `{`+plain+`,"tokens":{"in":100,"out":5,"cache_write":40,"scope":"partial"},
		"client_version":"0.8.0","test_evidence":"files_present","tests_touched":false,"approvals_by":{"permission":2,"bribe":1},
		"derived_from":"docs","derived_source":"docs:retries","permission_granted":"2026-01-02","reference":"task-7",
		"human_stops":"three","replay":"maybe","lost_since_last":2,"declined_since_last":1,"classify_runner_up":"feature"}`)
	if code != 201 || m["reference"] != "task-7" || str(m["treatment"]) != `{"reasons":[],"status":"counted"}` {
		t.Fatalf("%d %v", code, m)
	}
	d := m["dropped_tags"].(map[string]any)
	if str(d["human_stops"]) != `["three"]` || str(d["replay"]) != `["maybe"]` || str(d["approvals_by"]) != `["bribe"]` || len(d) != 3 {
		t.Fatalf("dropped: %v", d)
	}
	var extra string
	s.st.db.QueryRow(`SELECT extra FROM receipt`).Scan(&extra)
	want := `{"approvals_by":{"permission":2},"classify_runner_up":"feature","client_version":"0.8.0","derived_source":"docs:retries","permission_granted":"2026-01-02","test_evidence":"files_present","tests_touched":false,"tokens_cache_write":40,"tokens_scope":"partial"}`
	if extra != want {
		t.Fatalf("stored %s", extra)
	}
	if str(s.st.counts("declined", 0)) != `{"":1}` || str(s.st.counts("lost", 0)) != `{"":2}` {
		t.Fatal(s.st.counts("declined", 0), s.st.counts("lost", 0))
	}
	// derived_source needs derived_from, and more cache writes than input are impossible
	_, m = call(t, "POST", ts.URL+"/v1/receipts", key, `{`+plain+`,"derived_source":"x","tokens":{"in":1,"cache_write":2}}`)
	if d = m["dropped_tags"].(map[string]any); d["derived_source"] == nil || d["tokens.cache_write"] == nil {
		t.Fatal(m)
	}
	x, y := &Card{TaskType: "bugfix"}, &Card{TaskType: "bugfix"}
	y.Reference, y.RunID, y.ClientVersion, y.Tokens.Scope = []byte(`"a"`), []byte(`"b"`), []byte(`"c"`), []byte(`"partial"`)
	if fingerprint(x) != fingerprint(y) {
		t.Fatal("optional fields must not make a repeat look new")
	}
	_, p, _ := getJSON(t, ts.URL+"/v1/preflight?task_type=bugfix")
	if s := str(p); strings.Contains(s, "docs:retries") || !strings.Contains(s, `"derived_from":{"docs":1,"not_stated":1,"ondorio":0,"other":0,"own":0}`) {
		t.Fatal(s)
	}
	rep := s.buildProduct(url.Values{})
	for _, k := range []string{"tests_touched", "files_present"} {
		if !strings.Contains(str(rep["declared"]), k) {
			t.Fatalf("admin declared: %s", str(rep["declared"]))
		}
	}
	if !strings.Contains(str(rep["sent_figures"]), `"approvals_permission":2`) || !strings.Contains(str(rep["integrity"]), `"harness":"hh"`) {
		t.Fatal(str(rep["sent_figures"]), str(rep["integrity"]))
	}
}

func TestTreatmentAndSetAsideTotals(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	_, m := call(t, "POST", ts.URL+"/v1/receipts", "", `{"task_type":"bugfix","model":"mm","harness":"hh","self_outcome":"unknown"}`)
	if str(m["treatment"]) != `{"reasons":["unknown_outcome","keyless"],"status":"unweighted"}` {
		t.Fatal(m["treatment"])
	}
	key := register(t, ts.URL)
	fast := `{"client_id":"0123456789abcdef0123","duration_s":1,"tokens":{"out":30000},` + plain + `}`
	for range 2 { // a resend says the same thing as the first answer
		_, m = call(t, "POST", ts.URL+"/v1/receipts", key, fast)
		if str(m["treatment"]) != `{"reasons":["implausible-speed"],"status":"set_aside"}` || m["set_aside"] != nil || !strings.Contains(m["delete_how"].(string), "ondorio delete rc_") {
			t.Fatal(m)
		}
	}
	_, st := call(t, "GET", ts.URL+"/v1/stats", "", "")
	if n := st["stats"].(map[string]any)["set_aside"].(map[string]any); n["implausible-speed"] != 1.0 || n["burst"] != 0.0 {
		t.Fatal(n)
	}
}

func TestRunIDTimesTheTaskAndFeedsTheFunnel(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	preflight := func() string {
		_, m := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix&template=1", "", "")
		id := m["run_id"].(string)
		if !reRunID.MatchString(id) || m["receipt_template"].(map[string]any)["arguments"].(map[string]any)["run_id"] != id {
			t.Fatal(m)
		}
		s.pmu.Lock()
		s.runs[id] = run{time.Now().Unix() - 100, variantCode, "bugfix"}
		s.pmu.Unlock()
		return id
	}
	first, second := preflight(), preflight()
	if first == second {
		t.Fatal("a cached answer must still get its own run_id")
	}
	send := func(id string) (dur int, src string) {
		code, m := call(t, "POST", ts.URL+"/v1/receipts", "", `{"run_id":"`+id+`",`+plain+`}`)
		if code != 201 {
			t.Fatal(code, m)
		}
		s.st.db.QueryRow(`SELECT duration_s, dur_src FROM receipt WHERE id=?`, m["receipt_id"]).Scan(&dur, &src)
		return dur, src
	}
	if d, src := send(first); d < 100 || d > 105 || src != "inferred" {
		t.Fatal(d, src)
	}
	if d, _ := send(first); d != 0 {
		t.Fatal("a run_id times one task")
	}
	_, st := call(t, "GET", ts.URL+"/v1/stats", "", "")
	if got := str(st["funnel"].(map[string]any)["by_task"]); got != `[{"preflights":2,"ratio":0.5,"receipts":1,"task_type":"bugfix","variant":"code"}]` {
		t.Fatal(got)
	}
	// MCP answers carry one too
	out, _ := mcpCall(t, ts.URL, "", "ondorio_preflight", `{"task_type":"bugfix"}`)
	if id, _ := out["run_id"].(string); !reRunID.MatchString(id) {
		t.Fatal(out)
	}
}

func TestAliasesAndIgnoredFieldTally(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	code, m := call(t, "POST", ts.URL+"/v1/receipts", "", `{`+plain+`,"duration_ms":90400,"input_tokens":10,"tokens":{"output":7},"cost_usd":0.5,"notes":"secret text","my_private_name":1}`)
	if code != 201 || str(m["normalized"]) != `{"fields":{"cost_usd":"cost_usd_est","duration_ms":"duration_s","input_tokens":"tokens.in","tokens.output":"tokens.out"}}` {
		t.Fatal(code, m)
	}
	var d, in, out int
	var cost float64
	s.st.db.QueryRow(`SELECT duration_s, tokens_in, tokens_out, cost_usd FROM receipt`).Scan(&d, &in, &out, &cost)
	if d != 90 || in != 10 || out != 7 || cost != 0.5 {
		t.Fatal(d, in, out, cost)
	}
	got := s.st.counts("ignored:", 0)
	if got["notes"] != 1 || got["other"] != 1 || got["duration_ms"] != 1 || got["my_private_name"] != 0 {
		t.Fatal(got)
	}
	// beside a separate cache-write figure, input_tokens would under-count, so it is not taken
	_, m = call(t, "POST", ts.URL+"/v1/receipts", "", `{`+plain+`,"input_tokens":10,"cache_creation_input_tokens":99}`)
	if m["normalized"] != nil || !strings.Contains(str(m["ignored_fields"]), "input_tokens") {
		t.Fatal(m)
	}
}

func TestOutcomeStatusIsKeptApartFromOutcomes(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	_, m := call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"bugfix","model":"mm","harness":"hh","self_outcome":"unknown"}`)
	id := m["receipt_id"].(string)
	code, m := call(t, "POST", ts.URL+"/v1/outcomes", key, `{"receipt_id":"`+id+`","source":"client","ci_status":"no_runs","closed_reason":"window_closed","match_share":7}`)
	if code != 201 || str(m["dropped_tags"]) != `{"match_share":["7"]}` {
		t.Fatal(code, m)
	}
	if count(t, s, `SELECT COUNT(*) FROM outcome`) != 0 || count(t, s, `SELECT COUNT(*) FROM outcome_status`) != 2 || s.st.stats().Verified != 0 {
		t.Fatal("a status must not count as an outcome")
	}
	_, me := call(t, "GET", ts.URL+"/v1/me", key, "")
	r := me["recent"].([]any)[0].(map[string]any)
	if r["pending"] != true || !strings.Contains(str(r["status"]), `"signal":"ci_status","source":"client","value":"no_runs"`) {
		t.Fatal(r)
	}
	call(t, "POST", ts.URL+"/v1/outcomes", key, `{"receipt_id":"`+id+`","committed":true,"ci_status":"passed"}`)
	_, me = call(t, "GET", ts.URL+"/v1/me", key, "")
	r = me["recent"].([]any)[0].(map[string]any)
	if !strings.Contains(str(r["signals"]), `"signal":"committed","source":"agent","value":true`) {
		t.Fatal(r)
	}
	if code, m := call(t, "POST", ts.URL+"/v1/outcomes", key, `{"receipt_id":"`+id+`"}`); code != 400 {
		t.Fatal(code, m)
	}
	if code, m := call(t, "DELETE", ts.URL+"/v1/receipts/"+id, key, ""); code != 200 {
		t.Fatal(code, m)
	}
	if count(t, s, `SELECT COUNT(*) FROM outcome_status`) != 0 {
		t.Fatal("status left behind")
	}
}

func TestLateRatingWeighsLess(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	_, m := call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"writing","model":"mm","harness":"chatgpt","self_outcome":"unknown"}`)
	path := feedbackPath(t, m)
	s.st.db.Exec(`UPDATE feedback_link SET exp=?`, time.Now().Add(-24*time.Hour).Unix())
	resp, err := http.PostForm(ts.URL+path, url.Values{"answer": {"up"}})
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(err, resp.StatusCode)
	}
	rows, err := s.st.rows(filter{variant: variantGeneral, task: "writing"})
	if err != nil || len(rows) != 1 {
		t.Fatal(err, len(rows))
	}
	if score, w, _ := evaluate(&rows[0]); score != 1 || w != wLate {
		t.Fatal(score, w)
	}
}
