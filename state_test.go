package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestStatePage(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	code, body, _ := get(t, ts.URL+"/state", googlebot)
	if code != 200 || !strings.Contains(body, "State of the data") || !strings.Contains(body, "0 receipts from 0 contributors") ||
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
	if code != 201 || !strings.Contains(fmt.Sprint(dev), "Send your first receipt") {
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

func TestMCPReceiptWithoutKeyAutoRegisters(t *testing.T) {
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
	if r["_isError"] == true || devices() != 1 {
		t.Fatalf("keyless receipt: %v devices=%d", r, devices())
	}
	key, _ := r["device_key"].(string)
	if !strings.HasPrefix(key, "odk_") || r["receipt_id"] == nil || r["device_note"] == nil {
		t.Fatalf("response should carry device_key, device_note and receipt_id: %v", r)
	}
	// reusing the returned key makes no new device
	r2 := rcpt(`{"task_type":"bugfix","model":"model-a","harness":"mcp-client","self_outcome":"success","device_key":"` + key + `"}`)
	if r2["_isError"] == true || devices() != 1 {
		t.Fatalf("keyed receipt: %v devices=%d", r2, devices())
	}
	// the per-IP new-device limit (burst 5) still applies
	s.newDv = newLimiter(10.0/3600, 5)
	made := 0
	for i := 0; i < 8; i++ {
		if r := rcpt(`{"task_type":"bugfix","model":"model-b","harness":"mcp-client","self_outcome":"success"}`); r["_isError"] != true {
			made++
		}
	}
	if made > 5 {
		t.Fatalf("auto-register ignored the per-IP device limit: %d", made)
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
	if model != "claude-sonnet-5.5" {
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
