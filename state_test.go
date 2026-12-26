package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestStatePage(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	code, body, _ := get(t, ts.URL+"/state", googlebot)
	if code != 200 || !strings.Contains(body, "State of the data") || !strings.Contains(body, "out of 0 recorded. Senders with a device key: 0") ||
		!strings.Contains(body, "no task type has results yet") || !strings.Contains(body, `rel="canonical" href="https://ondorio.com/state"`) {
		t.Fatalf("empty state page: %d\n%s", code, body[:min(len(body), 1200)])
	}
	_, sm, _ := get(t, ts.URL+"/sitemap.xml", googlebot)
	if !strings.Contains(sm, "/state") {
		t.Error("state page missing from sitemap")
	}
}

func TestContactAndRegisterHint(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	c := *ts.Client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Get(ts.URL + "/contact")
	if err != nil || resp.StatusCode != 302 || resp.Header.Get("Location") != "/privacy" {
		t.Fatalf("/contact: %v %v", err, resp)
	}
	code, dev := post(t, ts.URL+"/v1/devices", "", "")
	if code != 201 || !strings.Contains(fmt.Sprint(dev), "/start") || strings.Contains(fmt.Sprint(dev), "Store the key") {
		t.Fatalf("register hint missing: %d %v", code, dev)
	}
}

// A category can have enough contributors while no single model does. Its page 404s, so the sitemap and /state must not list it.
func TestSitemapAndStateOnlyListRenderablePages(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	for _, m := range []string{"model-a", "model-b", "model-c"} { // 3 independent devices, 3 different models
		post(t, ts.URL+"/v1/receipts", register(t, ts.URL), codeCard("dedupe", "2-3", "20-99", m))
	}
	if ct, _ := s.st.categories(3); len(ct) != 1 {
		t.Fatalf("setup: want the category to count 3 contributors, got %v", ct)
	}
	if tasks, subs := s.publishedCells(); len(tasks)+len(subs) != 0 {
		t.Fatalf("no model has 3 contributors yet, nothing should be published: %v %v", tasks, subs)
	}
	if code, _, _ := get(t, ts.URL+"/code/refactor", googlebot); code != 404 {
		t.Fatalf("page should 404, got %d", code)
	}
	_, sm, _ := get(t, ts.URL+"/sitemap.xml", googlebot)
	if strings.Contains(sm, "/code/refactor") {
		t.Error("sitemap lists a page that 404s")
	}
	_, st, _ := get(t, ts.URL+"/state", googlebot)
	if !strings.Contains(st, "no task type has results yet") {
		t.Errorf("/state should not claim results: %s", st[:min(len(st), 600)])
	}
	for i := 0; i < 2; i++ { // two more devices on model-a: 3 independent contributors for one model
		post(t, ts.URL+"/v1/receipts", register(t, ts.URL), codeCard("dedupe", "2-3", "20-99", "model-a"))
	}
	if code, _, _ := get(t, ts.URL+"/code/refactor", googlebot); code == 200 {
		_, sm, _ = get(t, ts.URL+"/sitemap.xml", googlebot)
		if !strings.Contains(sm, "/code/refactor") {
			t.Error("a page that renders must be in the sitemap")
		}
	}
}

func TestMCPReceiptWithoutKeyIsAnonymous(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	devices := func() int { var n int; s.st.db.QueryRow(`SELECT COUNT(*) FROM device`).Scan(&n); return n }
	rcpt := func(args string) map[string]any {
		_, m := post(t, ts.URL+"/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ondorio_receipt","arguments":`+args+`}}`)
		txt := m["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
		var out map[string]any
		json.Unmarshal([]byte(txt), &out)
		out["_isError"] = m["result"].(map[string]any)["isError"]
		return out
	}
	// an invalid card must not create a device
	if r := rcpt(`{"task_type":"nonsense","model":"m1","harness":"h1","self_outcome":"success"}`); r["_isError"] != true || devices() != 0 {
		t.Fatalf("invalid card: %v devices=%d", r, devices())
	}
	r := rcpt(`{"task_type":"bugfix","model":"model-a","harness":"mcp-client","self_outcome":"success"}`)
	if r["_isError"] == true || r["identity"] != "anonymous" || r["device_key"] != nil || r["device_note"] != nil {
		t.Fatalf("keyless receipt should be anonymous and return no key: %v", r)
	}
	tok, _ := r["receipt_token"].(string)
	id, _ := r["receipt_id"].(string)
	if !strings.HasPrefix(tok, "ort_") || id == "" {
		t.Fatalf("response should carry receipt_id and receipt_token: %v", r)
	}
	// the token reports the outcome; a wrong token or no credential is refused
	out := func(args string) map[string]any {
		_, m := post(t, ts.URL+"/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ondorio_outcome","arguments":`+args+`}}`)
		res := m["result"].(map[string]any)
		var o map[string]any
		json.Unmarshal([]byte(res["content"].([]any)[0].(map[string]any)["text"].(string)), &o)
		o["_isError"] = res["isError"]
		return o
	}
	if o := out(`{"receipt_id":"` + id + `","receipt_token":"` + tok + `","committed":true}`); o["_isError"] == true {
		t.Fatalf("outcome by token: %v", o)
	}
	if o := out(`{"receipt_id":"` + id + `","receipt_token":"ort_wrongwrongwrongwrong","committed":true}`); o["_isError"] != true {
		t.Fatalf("wrong token must be refused: %v", o)
	}
	if o := out(`{"receipt_id":"` + id + `","committed":true}`); o["_isError"] != true {
		t.Fatalf("no credential must be refused: %v", o)
	}
	// a keyed receipt still works, and the anonymous limiter is per address
	key := register(t, ts.URL)
	if r2 := rcpt(`{"task_type":"bugfix","model":"model-a","harness":"mcp-client","self_outcome":"success","device_key":"` + key + `"}`); r2["_isError"] == true || r2["identity"] != nil {
		t.Fatalf("keyed receipt: %v", r2)
	}
	s.anonLive = newLimiter(1.0/3600, 3)
	made := 0
	for i := 0; i < 8; i++ {
		if r := rcpt(`{"task_type":"bugfix","model":"model-b","harness":"mcp-client","self_outcome":"success"}`); r["_isError"] != true {
			made++
		}
	}
	if made != 3 {
		t.Fatalf("anonymous limiter: %d accepted", made)
	}
}

func TestMCPTolerantInputAndClearErrors(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	call1 := func(tool, args string) map[string]any {
		_, m := post(t, ts.URL+"/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+args+`}}`)
		res := m["result"].(map[string]any)
		var out map[string]any
		json.Unmarshal([]byte(res["content"].([]any)[0].(map[string]any)["text"].(string)), &out)
		out["_isError"] = res["isError"]
		return out
	}
	// extra fields, capitals and spaces: still recorded, and the caller is told what was dropped
	r := call1("ondorio_receipt", `{"task_type":"Bugfix","model":"Claude Sonnet 5.5","harness":"Claude Code","self_outcome":"Success","project":"x","notes":"y"}`)
	if r["_isError"] == true || r["receipt_id"] == nil {
		t.Fatalf("tolerant receipt failed: %v", r)
	}
	ig, _ := r["ignored_fields"].([]any)
	if len(ig) != 2 {
		t.Fatalf("ignored_fields: %v", r["ignored_fields"])
	}
	var model string
	s.st.db.QueryRow(`SELECT model FROM receipt LIMIT 1`).Scan(&model)
	if model != "claude-sonnet-5-5" {
		t.Fatalf("model not normalised: %q", model)
	}
	if p := call1("ondorio_preflight", `{"task_type":"Bugfix","colour":"red"}`); p["_isError"] == true || p["ignored_fields"] == nil {
		t.Fatalf("tolerant preflight: %v", p)
	}
	// wrong type: names the field
	if e := call1("ondorio_receipt", `{"task_type":"bugfix","model":"m1","harness":"h1","self_outcome":"success","duration_s":"fast"}`); e["_isError"] != true || !strings.Contains(e["error"].(string), `"duration_s"`) {
		t.Fatalf("type error should name the field: %v", e)
	}
	// bad model: says what is accepted
	if e := call1("ondorio_receipt", `{"task_type":"bugfix","model":"!!","harness":"h1","self_outcome":"success"}`); !strings.Contains(e["error"].(string), "use the model id") {
		t.Fatalf("model error: %v", e)
	}
	// REST stays strict but explains
	if code, b := call(t, "POST", ts.URL+"/v1/outcomes", "", `{"receipt_id":"x","bogus":1}`); code == 200 {
		t.Fatalf("REST should stay strict: %s", b)
	}
	if e := strictJSON([]byte(`{"nope":1}`), &struct {
		A int `json:"a"`
	}{}); e == nil || !strings.Contains(e.Msg, `unknown field "nope"`) || !strings.Contains(e.Msg, "accepts: a") {
		t.Fatalf("unknown field message: %v", e)
	}
}

func TestMCPRejectReasonsMergeIntoSameCounters(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	rpc := func(args string) {
		post(t, ts.URL+"/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ondorio_receipt","arguments":`+args+`}}`)
	}
	rpc(`{"task_type":"nonsense","model":"m1","harness":"h1","self_outcome":"success"}`)
	rpc(`{"task_type":"nonsense","model":"m1","harness":"h1","self_outcome":"success"}`)
	rpc(`{"task_type":"bugfix","model":"m1","harness":"h1","self_outcome":"success","duration_s":"x"}`)
	s.rec.flush()
	sum := func(like string) (n int) {
		s.st.db.QueryRow(`SELECT COALESCE(SUM(requests),0) FROM tr_path WHERE path LIKE ? AND outcome='reject'`, like).Scan(&n)
		return
	}
	total, byReason := sum("mcp:tools/call:ondorio_receipt"), sum("mcp:reject:ondorio_receipt:%")
	if total != 3 || byReason != total {
		t.Fatalf("reasons must add up to the reject total: total=%d reasons=%d", total, byReason)
	}
	if sum("mcp:reject:ondorio_receipt:bad_enum") != 2 || sum("mcp:reject:ondorio_receipt:bad_json") != 1 {
		t.Fatal("reason split wrong")
	}
}

func TestMCPProbesInstructionsAndReceiptTemplate(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	rpc := func(body string) map[string]any { _, m := post(t, ts.URL+"/mcp", "", body); return m }
	for _, meth := range []string{"resources/list", "resources/templates/list", "prompts/list", "logging/setLevel"} {
		m := rpc(`{"jsonrpc":"2.0","id":1,"method":"` + meth + `"}`)
		if m["error"] != nil || m["result"] == nil {
			t.Errorf("%s should answer, got %v", meth, m)
		}
	}
	if m := rpc(`{"jsonrpc":"2.0","id":1,"method":"nonsense/x"}`); m["error"] == nil {
		t.Error("an unknown method must still be an error")
	}
	init := rpc(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)["result"].(map[string]any)
	if ins, _ := init["instructions"].(string); !strings.Contains(ins, "ondorio_preflight") || !strings.Contains(ins, "ondorio_receipt") {
		t.Errorf("initialize instructions: %v", init["instructions"])
	}
	m := rpc(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ondorio_preflight","arguments":{"task_type":"bugfix","stack":["go"]}}}`)
	var out map[string]any
	json.Unmarshal([]byte(m["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)), &out)
	if out["receipt_template"] != nil {
		t.Fatalf("the MCP preflight must not return a receipt template: %v", out["receipt_template"])
	}
	// REST returns it only on request
	_, r := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", "")
	if r["receipt_template"] != nil {
		t.Error("REST preflight returned receipt_template without ?template=1")
	}
	_, r = call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix&template=1", "", "")
	tpl, _ := r["receipt_template"].(map[string]any)
	if args, _ := tpl["arguments"].(map[string]any); tpl["tool"] != "ondorio_receipt" || args["task_type"] != "bugfix" || args["variant"] != "code" {
		t.Fatalf("receipt_template: %v", r["receipt_template"])
	}
	s.rec.flush()
	var n int
	s.st.db.QueryRow(`SELECT COALESCE(SUM(requests),0) FROM tr_path WHERE path IN ('mcp:resources/list','mcp:prompts/list') AND outcome='2xx'`).Scan(&n)
	if n != 2 {
		t.Errorf("probe counters: %d", n)
	}
}

func TestContributorsAreMinOfReposAndDevices(t *testing.T) {
	if independentCount(5, 1) != 1 || independentCount(1, 5) != 1 || independentCount(3, 4) != 3 {
		t.Fatal("independentCount must be the smaller")
	}
	rep := func(string) (float64, bool) { return 1, true }
	yes := true
	mk := func(dev, repo string) recRow {
		return recRow{dev: dev, indep: repo, model: "m1", self: "success", committed: &yes, surv: &yes, client: true}
	}
	// one device, three repos: one contributor
	rows := []recRow{mk("d1", "r1"), mk("d1", "r2"), mk("d1", "r3")}
	if a := aggregate(rows, 2, "code", rep); len(a.Models) != 0 {
		t.Fatalf("one device across repos must not clear min 2: %v", a.Models)
	}
	// two devices, two repos: two contributors
	if a := aggregate([]recRow{mk("d1", "r1"), mk("d2", "r2")}, 2, "code", rep); len(a.Models) != 1 || a.Models[0].NIndependent != 2 {
		t.Fatalf("two devices and repos should clear: %v", a.Models)
	}
	// two devices on the same repo: one contributor
	if a := aggregate([]recRow{mk("d1", "r1"), mk("d2", "r1")}, 2, "code", rep); len(a.Models) != 0 {
		t.Fatalf("one repo is one contributor: %v", a.Models)
	}
}

func TestModelSpellingsMerge(t *testing.T) {
	for in, want := range map[string]string{"Claude Sonnet 5.5": "claude-sonnet-5-5", "claude-sonnet-5.5": "claude-sonnet-5-5", "gpt-5.6": "gpt-5-6", "gpt-5-latest": "gpt-5", "llama3.1:8b": "llama3-1:8b"} {
		if got := canonModel(in); got != want {
			t.Errorf("canonModel(%q)=%q want %q", in, got, want)
		}
	}
	rep := func(string) (float64, bool) { return 1, true }
	yes := true
	rows := []recRow{{dev: "d1", indep: "r1", model: "claude-sonnet-5.5", self: "success", committed: &yes, surv: &yes, client: true}, {dev: "d2", indep: "r2", model: "claude-sonnet-5-5", self: "success", committed: &yes, surv: &yes, client: true}}
	if a := aggregate(rows, 2, "code", rep); len(a.Models) != 1 || a.Models[0].N != 2 {
		t.Fatalf("spellings should merge into one model: %v", a.Models)
	}
}

func TestMeShowsOwnDataAndWhy(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	if code, _ := call(t, "GET", ts.URL+"/v1/me", "", ""); code != 401 {
		t.Fatalf("/v1/me needs a key: %d", code)
	}
	key := register(t, ts.URL)
	post1 := func(self string) {
		call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"bugfix","model":"model-a","harness":"h-one","self_outcome":"`+self+`"}`)
	}
	post1("success")
	post1("unknown")
	code, m := call(t, "GET", ts.URL+"/v1/me", key, "")
	if code != 200 || m["kind"] != "ondorio.me" {
		t.Fatalf("me: %d %v", code, m)
	}
	rc := m["receipts"].(map[string]any)
	if rc["total"].(float64) != 2 || rc["live"].(float64) != 2 {
		t.Fatalf("receipt counts: %v", rc)
	}
	recent := m["recent"].([]any)
	why := map[string]string{}
	for _, r := range recent {
		r := r.(map[string]any)
		why[r["self_outcome"].(string)] = r["why"].(string)
	}
	if !strings.Contains(why["success"], "reduced weight") || !strings.Contains(why["unknown"], "unknown") {
		t.Fatalf("why: %v", why)
	}
	// another device's data never appears
	k2 := register(t, ts.URL)
	_, m2 := call(t, "GET", ts.URL+"/v1/me", k2, "")
	if m2["receipts"].(map[string]any)["total"].(float64) != 0 {
		t.Fatalf("leak across devices: %v", m2)
	}
	_ = s
}

func TestStateLeadsWithWeightedCountsAndShowsProgress(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	key := register(t, ts.URL)
	call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"bugfix","model":"model-a","harness":"h-one","self_outcome":"success"}`)
	call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"refactor","model":"model-a","harness":"h-one","self_outcome":"unknown"}`)
	_, body, _ := get(t, ts.URL+"/state", googlebot)
	if !strings.Contains(body, "1 receipts were reported live") || !strings.Contains(body, "out of 2 recorded") || !strings.Contains(body, "1 of 3 contributors") {
		t.Fatalf("state page: %s", body[strings.Index(body, "<h1"):min(len(body), strings.Index(body, "<h1")+1500)])
	}
}

func TestAdminMCPSummaryHasReasons(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	rpc := func(args string) {
		post(t, ts.URL+"/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ondorio_receipt","arguments":`+args+`}}`)
	}
	rpc(`{"task_type":"nonsense","model":"m1","harness":"h1","self_outcome":"success"}`)
	rpc(`{"task_type":"bugfix","model":"m1","harness":"h1","self_outcome":"maybe"}`)
	s.rec.flush()
	rows := s.mcpSummary(window{start: 0, end: time.Now().Unix()/60 + 120}, url.Values{})
	if len(rows) != 1 || rows[0]["name"] != "ondorio_receipt" || rows[0]["reject"].(int64) != 2 || rows[0]["reasons"].(map[string]int64)["bad_enum"] != 2 {
		t.Fatalf("mcp summary: %v", rows)
	}
}

// The State page leads with KPI tiles, shows progress toward a result with a link that pre-fills Try it, and charts receipts per week.
func TestStatePageTilesProgressAndWeeklyChart(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	key := register(t, ts.URL)
	call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"bugfix","model":"model-a","harness":"h-one","self_outcome":"success"}`)
	_, body, _ := get(t, ts.URL+"/state", googlebot)
	for _, want := range []string{`<ul class="tiles">`, "Live or git-checked", "Task types with results", `<progress max="3" value="1">`, "1 of 3 contributors",
		`href="/try?variant=code&amp;task=bugfix"`, "Receipts per week", `class="wk"`, "View as table", "1 receipts in the last 12 weeks"} {
		if !strings.Contains(body, want) {
			t.Errorf("state page missing %q", want)
		}
	}
	if strings.Contains(body, "<script>") {
		t.Error("state page must not need inline script")
	}
}
