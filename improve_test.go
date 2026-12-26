package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ---------- helpers ----------

// rcpt sends one receipt from a device and a verified outcome for it, and returns the receipt id.
func rcpt(t *testing.T, base, key, task, model string, stack []string, ok bool) string {
	t.Helper()
	sj, _ := json.Marshal(stack)
	code, m := call(t, "POST", base+"/v1/receipts", key,
		fmt.Sprintf(`{"v":1,"task_type":%q,"model":%q,"harness":"claude-code","stack":%s,"self_outcome":"success"}`, task, model, sj))
	if code != 201 {
		t.Fatalf("receipt %d %v", code, m)
	}
	id := m["receipt_id"].(string)
	code, m = call(t, "POST", base+"/v1/outcomes", key, fmt.Sprintf(`{"receipt_id":%q,"source":"client","committed":true,"survived_7d":%v}`, id, ok))
	if code != 201 {
		t.Fatalf("outcome %d %v", code, m)
	}
	return id
}

// seedN has n fresh devices each report one verified receipt.
func seedN(t *testing.T, base string, n int, task, model string, stack []string, ok bool) {
	t.Helper()
	for i := 0; i < n; i++ {
		rcpt(t, base, register(t, base), task, model, stack, ok)
	}
}

func getJSON(t *testing.T, url string) (int, map[string]any, http.Header) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m, resp.Header
}

func mcpCall(t *testing.T, base, key, tool, args string) (map[string]any, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("POST", base+"/mcp", strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args)))
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	txt := m["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var out map[string]any
	json.Unmarshal([]byte(txt), &out)
	return out, resp.Header
}

func firstStr(t *testing.T, v any, key string) string {
	t.Helper()
	l, _ := v.([]any)
	if len(l) == 0 {
		t.Fatalf("empty list for %s", key)
	}
	return l[0].(map[string]any)[key].(string)
}

// ---------- 1 + 2: stacks ----------

func TestStackAliasesAndHints(t *testing.T) {
	got, h, e := parseStack([]string{"TS", "typescript", " Next.js ", "unknown", "py"})
	if e != nil || strings.Join(got, ",") != "typescript,nextjs,python" {
		t.Fatalf("parseStack=%v %v", got, e)
	}
	if h.Normalized["ts"] != "typescript" || h.Normalized["next.js"] != "nextjs" || len(h.Ignored) != 1 {
		t.Fatalf("hints=%+v", h)
	}
	c := &Card{TaskType: "feature", Variant: "code", Model: "m1", Harness: "claude-code", SelfOutcome: "success", Stack: []string{"ts", "TypeScript", "golang"}}
	if e := validateCard(c); e != nil || strings.Join(c.Stack, ",") != "typescript,go" || c.stackNorm["ts"] != "typescript" {
		t.Fatalf("card stack=%v norm=%v %v", c.Stack, c.stackNorm, e)
	}
}

func TestAliasedStacksCountAsOne(t *testing.T) {
	ts, _ := testServer(t, 3)
	defer ts.Close()
	// three contributors who spell the same stack three ways are one stack with three contributors
	for _, sp := range []string{"ts", "typescript", "TypeScript"} {
		rcpt(t, ts.URL, register(t, ts.URL), "feature", "m-a", []string{sp}, true)
	}
	_, m, _ := getJSON(t, ts.URL+"/v1/leaderboard?task_type=feature&variant=code&group_by=stack&period=all")
	st, _ := m["stacks"].([]any)
	if len(st) != 1 || st[0].(map[string]any)["stack"] != "typescript" || st[0].(map[string]any)["n_independent"].(float64) != 3 {
		t.Fatalf("aliases should merge into one typescript row: %v", m["stacks"])
	}
	// a query with an alias is normalized and says so
	_, m, _ = getJSON(t, ts.URL+"/v1/leaderboard?task_type=feature&variant=code&stack=ts&period=all")
	if n, _ := m["normalized"].(map[string]any); n == nil || n["stack"].(map[string]any)["ts"] != "typescript" {
		t.Fatalf("missing normalized hint: %v", m["normalized"])
	}
	if len(m["models"].([]any)) != 1 {
		t.Fatalf("alias query should find the data: %v", m["models"])
	}
	// the receipt answer reports what it rewrote
	code, r := call(t, "POST", ts.URL+"/v1/receipts", register(t, ts.URL), `{"v":1,"task_type":"feature","model":"mm","harness":"h1","stack":["py"],"self_outcome":"success"}`)
	if code != 201 || r["normalized"].(map[string]any)["stack"].(map[string]any)["py"] != "python" {
		t.Fatalf("receipt hint: %d %v", code, r)
	}
}

func TestStackFilterRequiresAllTokens(t *testing.T) {
	ts, _ := testServer(t, 2)
	defer ts.Close()
	seedN(t, ts.URL, 2, "feature", "m-a", []string{"typescript"}, true)           // plain TypeScript
	seedN(t, ts.URL, 2, "feature", "m-b", []string{"typescript", "nextjs"}, true) // TypeScript + Next.js
	_, m, _ := getJSON(t, ts.URL+"/v1/leaderboard?task_type=feature&variant=code&stack=typescript,nextjs&period=all")
	ms := m["models"].([]any)
	if len(ms) != 1 || ms[0].(map[string]any)["model"] != "m-b" {
		t.Fatalf("stack filter must require all tokens, got %v", ms)
	}
	_, m, _ = getJSON(t, ts.URL+"/v1/leaderboard?task_type=feature&variant=code&stack=typescript&period=all")
	if len(m["models"].([]any)) != 2 {
		t.Fatalf("one token matches both: %v", m["models"])
	}
}

func TestGroupByStack(t *testing.T) {
	ts, _ := testServer(t, 2)
	defer ts.Close()
	seedN(t, ts.URL, 3, "feature", "m-a", []string{"go"}, true)
	seedN(t, ts.URL, 3, "feature", "m-a", []string{"python"}, false)
	_, m, _ := getJSON(t, ts.URL+"/v1/leaderboard?task_type=feature&variant=code&group_by=stack&period=all")
	if m["group_by"] != "stack" || m["models"] != nil {
		t.Fatalf("group_by stack: %v", m)
	}
	st := m["stacks"].([]any)
	if len(st) != 2 || st[0].(map[string]any)["stack"] != "go" || st[1].(map[string]any)["stack"] != "python" {
		t.Fatalf("go should outrank python: %v", st)
	}
	if st[0].(map[string]any)["model"] != nil {
		t.Fatalf("a stack row has no model: %v", st[0])
	}
	if code, _, _ := getJSON(t, ts.URL+"/v1/leaderboard?task_type=feature&variant=code&group_by=colour&period=all"); code != 400 {
		t.Fatalf("bad group_by should be 400, got %d", code)
	}
}

// ---------- 3 + 4: ranking, recommendation, recency ----------

func verifiedRows(n int, model string, wins int, ts int64) []recRow {
	yes, no := true, false
	var rows []recRow
	for i := 0; i < n; i++ {
		s := &no
		if i < wins {
			s = &yes
		}
		d := fmt.Sprintf("%s-%d", model, i)
		rows = append(rows, recRow{dev: d, indep: d, model: model, self: "success", committed: &yes, surv: s, client: true, ts: ts})
	}
	return rows
}

func TestRankByIntervalNotRawRate(t *testing.T) {
	rep := func(string) (float64, bool) { return 1, true }
	now := time.Now().Unix()
	rows := append(verifiedRows(3, "tiny", 3, now), verifiedRows(200, "big", 170, now)...)
	a := aggregate(rows, 3, "code", rep)
	if len(a.Models) != 2 || a.Models[0].Model != "big" {
		t.Fatalf("200 receipts at 85%% must outrank 3 at 100%%: %+v", a.Models)
	}
	if a.Models[1].CILo > 0.5 || a.Models[1].CIHi < 0.95 {
		t.Fatalf("3 of 3 should have a wide interval: %+v", a.Models[1])
	}
	// the big model's interval overlaps the tiny one's, so there is no clear winner yet
	if rec, why := pickRecommended(a.Models, 0, 0); rec != nil || why == "" {
		t.Fatalf("overlapping intervals must not recommend: %v %q", rec, why)
	}
	// a clearly better model does get named
	rows = append(verifiedRows(100, "good", 95, now), verifiedRows(100, "poor", 40, now)...)
	a = aggregate(rows, 3, "code", rep)
	if rec, _ := pickRecommended(a.Models, 0, 0); rec != "good" {
		t.Fatalf("clear winner expected: %+v", a.Models)
	}
	// one model alone is recommended
	if rec, _ := pickRecommended(a.Models[:1], 0, 0); rec != "good" {
		t.Fatalf("single model: %v", rec)
	}
}

func TestLoneModelThatMostlyFailsIsNotRecommended(t *testing.T) {
	for _, m := range []ModelRow{{Model: "one-failure", N: 1, Success: 0}, {Model: "even-split", N: 2, Success: .5}, {Model: "mostly-fails", N: 9, Success: .2}} {
		if rec, why := pickRecommended([]ModelRow{m}, 0, 0); rec != nil || why == "" {
			t.Fatalf("%s must not be recommended: %v", m.Model, rec)
		}
	}
}

func TestWeakerSourceCannotOverturnStrongerOne(t *testing.T) {
	st, err := openStore(filepath.Join(t.TempDir(), "rank.db"))
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	send := func(id string, o OutcomeReq) {
		if err := st.insertOutcome(id, 1, &o); err != nil {
			t.Fatal(err)
		}
	}
	latest := func(id, col string) (v int) {
		if err := st.db.QueryRow(`SELECT COALESCE(`+col+`,-1) FROM receipt_latest WHERE receipt_id=?`, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	send("rated", OutcomeReq{Source: "human", ReceiptID: "rated", Accepted: &no})
	send("rated", OutcomeReq{Source: "agent", ReceiptID: "rated", Accepted: &yes, Reused: &yes})
	// signals the rating did not send are kept, but only the accepted one counts as the person's
	if latest("rated", "accepted") != 0 || latest("rated", "reused") != 1 || latest("rated", "by_human") != int(bAccepted) {
		t.Fatal("the agent overturned the rating")
	}
	send("checked", OutcomeReq{Source: "agent", ReceiptID: "checked", Accepted: &yes, CIPassed: &yes})
	send("checked", OutcomeReq{Source: "client", ReceiptID: "checked", Committed: &no})
	if latest("checked", "ci_passed") != 1 || latest("checked", "committed") != 0 || latest("checked", "by_client") != int(bCommitted) {
		t.Fatal("agent claims must not take the weight of a git check")
	}
	send("checked", OutcomeReq{Source: "client", ReceiptID: "checked", CIPassed: &no})
	send("checked", OutcomeReq{Source: "agent", ReceiptID: "checked", Committed: &yes})
	if latest("checked", "committed") != 0 || latest("checked", "ci_passed") != 0 || latest("checked", "client") != 1 {
		t.Fatal("client signals must accumulate and stay")
	}
}

func TestRecommendationRespectsBudget(t *testing.T) {
	c1, c2 := 1.0, 9.0
	ms := []ModelRow{{Model: "pricey", CILo: .9, CIHi: .99, CostP50: &c2}, {Model: "cheap", Success: .8, N: 5, CILo: .3, CIHi: .9, CostP50: &c1}}
	rec, _ := pickRecommended(ms, 2, 0)
	if rec != "cheap" || ms[0].WithinBudget == nil || *ms[0].WithinBudget {
		t.Fatalf("budget must exclude the pricey model: %v %+v", rec, ms)
	}
}

func TestRecencyDecay(t *testing.T) {
	rep := func(string) (float64, bool) { return 1, true }
	now := time.Now()
	day := int64(86400)
	// "stale" succeeded 90 days ago, "fresh" succeeded today; both models also have one failure of the opposite age
	mk := func(model string, ok bool, age int64) recRow {
		yes := true
		d := fmt.Sprintf("%s-%v-%d", model, ok, age)
		return recRow{dev: d, indep: d, model: model, self: "success", committed: &yes, surv: &ok, client: true, ts: now.Unix() - age*day}
	}
	rows := []recRow{mk("m", true, 90), mk("m", true, 90), mk("m", false, 0), mk("m", false, 0)}
	a := aggregate(rows, 1, "code", rep)
	if a.Models[0].Success >= 0.5 {
		t.Fatalf("recent failures must outweigh 90-day-old successes: %+v", a.Models[0])
	}
	// with decay switched off the same rows are 50/50
	b := aggregateWith(rows, 1, "code", rep, aggOpts{GroupBy: "model", Now: now})
	if b.Models[0].Success != 0.5 {
		t.Fatalf("without decay: %+v", b.Models[0])
	}
	if decay(45, 45) < 0.499 || decay(45, 45) > 0.501 || decay(0, 45) != 1 || decay(10, 0) != 1 {
		t.Fatal("decay math")
	}
	if a.Models[0].EffectiveN >= b.Models[0].EffectiveN {
		t.Fatalf("decay should shrink effective n: %v vs %v", a.Models[0].EffectiveN, b.Models[0].EffectiveN)
	}
}

func TestPreflightPeriod(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	rcpt(t, ts.URL, register(t, ts.URL), "feature", "m-a", []string{"go"}, true)
	// move that receipt 60 days into the past
	if _, err := s.st.db.Exec(`UPDATE receipt SET ts=ts-60*86400`); err != nil {
		t.Fatal(err)
	}
	_, m, _ := getJSON(t, ts.URL+"/v1/preflight?task_type=feature&variant=code")
	if m["confidence"] == "none" {
		t.Fatalf("default period is all: %v", m)
	}
	_, m, _ = getJSON(t, ts.URL+"/v1/preflight?task_type=feature&variant=code&period=30d")
	if m["confidence"] != "none" {
		t.Fatalf("30d period should exclude a 60-day-old receipt: %v", m["models"])
	}
	if code, _, _ := getJSON(t, ts.URL+"/v1/preflight?task_type=feature&variant=code&period=2d"); code != 400 {
		t.Fatalf("bad period: %d", code)
	}
	out, _ := mcpCall(t, ts.URL, "", "ondorio_preflight", `{"task_type":"feature","variant":"code","period":"30d"}`)
	if out["confidence"] != "none" {
		t.Fatalf("mcp period: %v", out)
	}
}

// ---------- 5 + 6: MCP parity and useful empty answers ----------

func TestMCPEmptyAnswerHasProgressAndClosest(t *testing.T) {
	ts, _ := testServer(t, 3)
	defer ts.Close()
	// refactor has a result; feature has two contributors, one short of the minimum
	seedN(t, ts.URL, 3, "refactor", "m-a", []string{"go"}, true)
	seedN(t, ts.URL, 2, "feature", "m-b", []string{"go"}, true)
	for name, v := range map[string]map[string]any{
		"mcp": func() map[string]any {
			o, _ := mcpCall(t, ts.URL, "", "ondorio_preflight", `{"task_type":"feature","variant":"code"}`)
			return o
		}(),
		"http": func() map[string]any {
			_, m, _ := getJSON(t, ts.URL+"/v1/preflight?task_type=feature&variant=code")
			return m
		}(),
	} {
		if v["confidence"] != "none" {
			t.Fatalf("%s: %v", name, v)
		}
		p, _ := v["progress"].(map[string]any)
		if p == nil || p["contributors"].(float64) != 2 || p["needed"].(float64) != 3 {
			t.Fatalf("%s progress: %v", name, v["progress"])
		}
		c, _ := v["closest"].(map[string]any)
		if c == nil || c["task_type"] != "refactor" || c["different_kind_of_work"] != true || c["top_model"].(map[string]any)["model"] != "m-a" {
			t.Fatalf("%s closest: %v", name, v["closest"])
		}
	}
	// no other kind of work has a result: progress only, no closest
	ts2, _ := testServer(t, 3)
	defer ts2.Close()
	seedN(t, ts2.URL, 1, "refactor", "m-a", []string{"go"}, true)
	_, m, _ := getJSON(t, ts2.URL+"/v1/preflight?task_type=docs&variant=code")
	if m["closest"] != nil || m["progress"] == nil {
		t.Fatalf("no neighbour with data: %v", m)
	}
}

func TestProgressUsesInferredVariant(t *testing.T) {
	ts, _ := testServer(t, 3)
	defer ts.Close()
	// "writing" only exists in normal mode; progress must count normal receipts even when the query names no variant
	for i := 0; i < 2; i++ {
		call(t, "POST", ts.URL+"/v1/receipts", register(t, ts.URL), `{"task_type":"writing","model":"mm","harness":"chatgpt","self_outcome":"success"}`)
	}
	_, m, _ := getJSON(t, ts.URL+"/v1/preflight?task_type=writing")
	if p, _ := m["progress"].(map[string]any); p == nil || p["contributors"].(float64) != 2 {
		t.Fatalf("progress for a variant-less normal query: %v", m["progress"])
	}
}

func TestMCPSignedAndMe(t *testing.T) {
	// the plain test server has no signer: attach one and check the header carries a valid signature over the body
	sv, s := testServer(t, 1)
	defer sv.Close()
	sg, err := loadSigner(t.TempDir() + "/x.db")
	if err != nil {
		t.Fatal(err)
	}
	s.sign = sg
	key := register(t, sv.URL)
	rcpt(t, sv.URL, key, "feature", "m-a", []string{"go"}, true)
	_, r := call(t, "POST", sv.URL+"/v1/receipts", key, `{"v":1,"task_type":"bugfix","model":"m-a","harness":"h1","self_outcome":"unknown"}`)
	pendingID := r["receipt_id"].(string)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	resp, err := http.Post(sv.URL+"/mcp", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	hdr := resp.Header.Get("X-Ondorio-Signature")
	if !strings.HasPrefix(hdr, "v1; kid=") {
		t.Fatalf("MCP answer not signed: %q", hdr)
	}
	var ts, sig string
	for _, part := range strings.Split(hdr, "; ") {
		switch {
		case strings.HasPrefix(part, "ts="):
			ts = strings.TrimPrefix(part, "ts=")
		case strings.HasPrefix(part, "sig="):
			sig = strings.TrimPrefix(part, "sig=")
		}
	}
	raw64, _ := base64.RawURLEncoding.DecodeString(sig)
	if !ed25519.Verify(sg.pub, signingMessage(ts, "/mcp", raw), raw64) {
		t.Fatal("MCP signature does not verify")
	}
	// a tool call is signed too
	_, h2 := mcpCall(t, sv.URL, "", "ondorio_taxonomy", `{}`)
	if h2.Get("X-Ondorio-Signature") == "" {
		t.Fatal("tool call not signed")
	}

	// ondorio_me lists receipts; pending_only keeps the ones with no outcome
	out, _ := mcpCall(t, sv.URL, key, "ondorio_me", `{"pending_only":true}`)
	rec, _ := out["recent"].([]any)
	if len(rec) != 1 || rec[0].(map[string]any)["receipt_id"] != pendingID || rec[0].(map[string]any)["pending"] != true {
		t.Fatalf("pending list: %v", out["recent"])
	}
	if out["summary"].(map[string]any)["pending_outcome"].(float64) != 1 {
		t.Fatalf("summary: %v", out["summary"])
	}
	all, _ := mcpCall(t, sv.URL, key, "ondorio_me", `{}`)
	if len(all["recent"].([]any)) != 2 {
		t.Fatalf("all receipts: %v", all["recent"])
	}
	// without a key the tool refuses
	bad, _ := mcpCall(t, sv.URL, "", "ondorio_me", `{}`)
	if bad["kind"] != "ondorio.error" {
		t.Fatalf("anonymous me should be an error: %v", bad)
	}
	// the receipt the agent just learned about can be reported
	if o, _ := mcpCall(t, sv.URL, key, "ondorio_outcome", fmt.Sprintf(`{"receipt_id":%q,"committed":true}`, pendingID)); o["ok"] != true {
		t.Fatalf("outcome: %v", o)
	}
	after, _ := mcpCall(t, sv.URL, key, "ondorio_me", `{"pending_only":true}`)
	if len(after["recent"].([]any)) != 0 {
		t.Fatalf("receipt should no longer be pending: %v", after["recent"])
	}
	// HTTP view agrees
	_, hm := call(t, "GET", sv.URL+"/v1/me?pending=1&limit=5", key, "")
	if hm["summary"].(map[string]any)["pending_outcome"].(float64) != 0 {
		t.Fatalf("http me: %v", hm["summary"])
	}
}

// ---------- 7: feedback links ----------

func feedbackPath(t *testing.T, r map[string]any) string {
	t.Helper()
	u, _ := r["feedback_url"].(string)
	if !strings.HasPrefix(u, "https://ondorio.com/f/fb_") {
		t.Fatalf("feedback_url: %v", r)
	}
	return strings.TrimPrefix(u, "https://ondorio.com")
}

func TestFeedbackLink(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	// code receipts get no link; normal-mode receipts do
	_, cr := call(t, "POST", ts.URL+"/v1/receipts", key, `{"v":1,"task_type":"bugfix","model":"mm","harness":"h1","self_outcome":"success"}`)
	if cr["feedback_url"] != nil {
		t.Fatalf("code receipt must not get a feedback link: %v", cr)
	}
	code, r := call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"writing","model":"mm","harness":"chatgpt","self_outcome":"unknown"}`)
	if code != 201 {
		t.Fatalf("receipt %d %v", code, r)
	}
	path := feedbackPath(t, r)
	id := r["receipt_id"].(string)

	// GET shows the question and records nothing
	resp, _ := http.Get(ts.URL + path)
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(page), "Yes, useful") || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("page: %d %s", resp.StatusCode, page)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self'") || strings.Contains(csp, "form-action 'none'") {
		t.Fatalf("feedback page must allow its own form post, csp: %s", csp)
	}
	var n int
	s.st.db.QueryRow(`SELECT COUNT(*) FROM outcome WHERE receipt_id=?`, id).Scan(&n)
	if n != 0 {
		t.Fatal("GET must not record an outcome")
	}

	// POST records a human outcome: accepted, with the share edited
	post := func(p string, v url.Values) int {
		r, err := http.PostForm(ts.URL+p, v)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := post(path, url.Values{"answer": {"maybe"}}); c != 400 {
		t.Fatalf("unknown answer: %d", c)
	}
	if c := post(path, url.Values{"answer": {"up"}, "edited": {"0.25"}}); c != 200 {
		t.Fatalf("post: %d", c)
	}
	var src string
	var acc, ed any
	s.st.db.QueryRow(`SELECT source, accepted, edited FROM outcome WHERE receipt_id=?`, id).Scan(&src, &acc, &ed)
	if src != "human" || fmt.Sprint(acc) != "1" || fmt.Sprint(ed) != "0.25" {
		t.Fatalf("outcome: %v %v %v", src, acc, ed)
	}
	var human int
	s.st.db.QueryRow(`SELECT human FROM receipt_latest WHERE receipt_id=?`, id).Scan(&human)
	if human != 1 {
		t.Fatal("receipt_latest should flag the human signal")
	}
	// a value that was not offered is dropped, not stored
	post(path, url.Values{"answer": {"up"}, "edited": {"0.9"}})
	s.st.db.QueryRow(`SELECT edited FROM receipt_latest WHERE receipt_id=?`, id).Scan(&ed)
	if fmt.Sprint(ed) != "0.25" {
		t.Fatalf("edited should be unchanged: %v", ed)
	}
	// use limit
	for i := 0; i < 5; i++ {
		post(path, url.Values{"answer": {"down"}})
	}
	if c := post(path, url.Values{"answer": {"up"}}); c != 410 {
		t.Fatalf("exhausted link: %d", c)
	}
	// expiry and junk tokens
	_, r2 := call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"research","model":"m2x","harness":"chatgpt","self_outcome":"unknown"}`)
	p2 := feedbackPath(t, r2)
	s.st.db.Exec(`UPDATE feedback_link SET exp=1`)
	if resp, _ := http.Get(ts.URL + p2); resp.StatusCode != 410 {
		t.Fatalf("expired: %d", resp.StatusCode)
	}
	for _, bad := range []string{"/f/nope", "/f/fb_aaaaaaaaaaaaaaaaaaaa"} {
		if resp, _ := http.Get(ts.URL + bad); resp.StatusCode != 404 {
			t.Fatalf("%s: %d", bad, resp.StatusCode)
		}
	}
	// the token is stored only as a hash
	var cnt int
	s.st.db.QueryRow(`SELECT COUNT(*) FROM feedback_link WHERE token_hash LIKE 'fb_%'`).Scan(&cnt)
	if cnt != 0 {
		t.Fatal("raw token stored")
	}
}

func TestHumanSignalWeight(t *testing.T) {
	yes := true
	ok, w, ver := evaluate(&recRow{self: "unknown", accepted: &yes, human: true})
	if ok != 1 || w != wHuman || ver {
		t.Fatalf("human thumbs-up: %v %v %v", ok, w, ver)
	}
	if _, w, _ := evaluate(&recRow{self: "unknown", accepted: &yes}); w != wAgent {
		t.Fatalf("agent-reported weight %v", w)
	}
	if _, w, _ := evaluate(&recRow{self: "unknown", accepted: &yes, client: true}); w != wVerified {
		t.Fatalf("client weight %v", w)
	}
	// a person's "I rewrote most of it" is not a success even when they accepted it
	half := 0.75
	if score, _, _ := evaluate(&recRow{self: "unknown", accepted: &yes, edited: &half, human: true}); score > 0 {
		t.Fatal("heavily edited output is not a success")
	}
}

func TestMCPReceiptReturnsFeedbackLink(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	out, _ := mcpCall(t, ts.URL, "", "ondorio_receipt", `{"task_type":"writing","model":"mm","harness":"chatgpt","self_outcome":"success","stack":["ts"]}`)
	if out["receipt_id"] == nil || out["feedback_url"] == nil || out["receipt_token"] == nil || out["device_key"] != nil {
		t.Fatalf("mcp receipt: %v", out)
	}
	if n, _ := out["normalized"].(map[string]any); n == nil {
		t.Fatalf("mcp receipt should report normalized stack: %v", out)
	}
}

// ---------- 8: receipt_latest and single-pass preflight ----------

func TestReceiptLatestKeepsNewestNonNull(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	_, r := call(t, "POST", ts.URL+"/v1/receipts", key, `{"v":1,"task_type":"bugfix","model":"mm","harness":"h1","self_outcome":"unknown"}`)
	id := r["receipt_id"].(string)
	// the agent's newest values merge; the client's replace them, and a later agent claim changes nothing
	for _, body := range []string{`{"committed":true}`, `{"committed":false,"ci_passed":true}`, `{"survived_7d":true,"source":"client"}`, `{"rewritten":0.3,"source":"client"}`, `{"committed":true,"rewritten":0.9}`} {
		b := strings.Replace(body, "{", `{"receipt_id":"`+id+`",`, 1)
		if code, m := call(t, "POST", ts.URL+"/v1/outcomes", key, b); code != 201 {
			t.Fatalf("%d %v", code, m)
		}
	}
	rows, err := s.st.rows(filter{variant: "code", task: "bugfix"})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %v %v", rows, err)
	}
	r0 := rows[0]
	// signals the client did not send are kept from the agent
	if r0.committed == nil || !*r0.committed || r0.ci == nil || r0.surv == nil || !*r0.surv || r0.rewritten == nil || *r0.rewritten != 0.3 || !r0.client {
		t.Fatalf("latest signals wrong: committed=%v ci=%v surv=%v rw=%v client=%v", r0.committed, r0.ci, r0.surv, r0.rewritten, r0.client)
	}
}

func TestReceiptLatestBackfill(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	id := rcpt(t, ts.URL, key, "bugfix", "mm", []string{"go"}, true)
	// simulate a database from before the table existed
	s.st.db.Exec(`DELETE FROM receipt_latest`)
	if rows, _ := s.st.rows(filter{variant: "code", task: "bugfix"}); rows[0].surv != nil {
		t.Fatal("precondition: latest table emptied")
	}
	if err := backfillLatest(s.st.db); err != nil {
		t.Fatal(err)
	}
	rows, _ := s.st.rows(filter{variant: "code", task: "bugfix"})
	if len(rows) != 1 || rows[0].surv == nil || !*rows[0].surv || !rows[0].client {
		t.Fatalf("backfill failed for %s: %+v", id, rows)
	}
}

func TestOldStackTokensAreFoldedOnMigrate(t *testing.T) {
	_, s := testServer(t, 1)
	s.st.db.Exec(`INSERT INTO receipt_stack(receipt_id, token) VALUES('r1','ts'),('r1','typescript'),('r2','py')`)
	if err := foldStackAliases(s.st.db); err != nil {
		t.Fatal(err)
	}
	var got []string
	rs, _ := s.st.db.Query(`SELECT receipt_id||':'||token FROM receipt_stack ORDER BY 1`)
	for rs.Next() {
		var x string
		rs.Scan(&x)
		got = append(got, x)
	}
	rs.Close()
	if strings.Join(got, ",") != "r1:typescript,r2:python" {
		t.Fatalf("fold: %v", got)
	}
}

func TestPreflightNarrowsInMemoryLikeSQL(t *testing.T) {
	ts, s := testServer(t, 2)
	defer ts.Close()
	seedN(t, ts.URL, 2, "feature", "m-a", []string{"go"}, true)
	seedN(t, ts.URL, 2, "feature", "m-b", []string{"go", "sqlite"}, true)
	all, _ := s.st.rows(filter{variant: "code", task: "feature"})
	for _, f := range []filter{{stack: []string{"go"}}, {stack: []string{"go", "sqlite"}}, {stack: []string{"sqlite", "rust"}}, {stack: []string{"go", "go"}}} {
		f.variant, f.task = "code", "feature"
		sqlRows, _ := s.st.rows(f)
		n := 0
		for i := range all {
			if matchRow(f, &all[i]) {
				n++
			}
		}
		if n != len(sqlRows) {
			t.Fatalf("stack %v: memory filter %d vs sql %d", f.stack, n, len(sqlRows))
		}
	}
	// and the preflight level fallback still works: asking for go+rust falls back to the whole task
	_, m, _ := getJSON(t, ts.URL+"/v1/preflight?task_type=feature&variant=code&stack=go,rust")
	if m["confidence"] == "none" || m["match"].(map[string]any)["level"] != "task" {
		t.Fatalf("fallback: %v", m["match"])
	}
}

// ---------- smaller items: key lifecycle ----------

func TestRotateRevokeForget(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	rcpt(t, ts.URL, key, "feature", "mm", []string{"go"}, true)

	// rotate: new key works, old key does not, receipts stay
	code, m := call(t, "POST", ts.URL+"/v1/devices/rotate", key, "")
	if code != 200 || m["device_key"] == nil {
		t.Fatalf("rotate %d %v", code, m)
	}
	nk := m["device_key"].(string)
	if c, _ := call(t, "GET", ts.URL+"/v1/me", key, ""); c != 401 {
		t.Fatalf("old key still works: %d", c)
	}
	code, me := call(t, "GET", ts.URL+"/v1/me", nk, "")
	if code != 200 || me["receipts"].(map[string]any)["total"].(float64) != 1 {
		t.Fatalf("new key: %d %v", code, me)
	}
	if c, _ := call(t, "POST", ts.URL+"/v1/devices/rotate", "", ""); c != 401 {
		t.Fatalf("rotate without key: %d", c)
	}

	// deleting needs an explicit confirmation
	if c, _ := call(t, "POST", ts.URL+"/v1/devices/revoke", nk, `{"delete_data":true}`); c != 400 {
		t.Fatalf("delete without confirm: %d", c)
	}
	var n int
	s.st.db.QueryRow(`SELECT COUNT(*) FROM receipt`).Scan(&n)
	if n != 1 {
		t.Fatal("data deleted without confirmation")
	}

	// revoke keeps the data
	k2 := register(t, ts.URL)
	rcpt(t, ts.URL, k2, "feature", "mm", []string{"go"}, true)
	if c, r := call(t, "POST", ts.URL+"/v1/devices/revoke", k2, ""); c != 200 || r["revoked"] != true {
		t.Fatalf("revoke %d %v", c, r)
	}
	if c, _ := call(t, "GET", ts.URL+"/v1/me", k2, ""); c != 401 {
		t.Fatalf("revoked key works: %d", c)
	}
	s.st.db.QueryRow(`SELECT COUNT(*) FROM receipt`).Scan(&n)
	if n != 2 {
		t.Fatalf("revoke must keep receipts: %d", n)
	}

	// forget deletes everything for that device and nothing else
	code, r := call(t, "POST", ts.URL+"/v1/devices/revoke", nk, `{"delete_data":true,"confirm":true}`)
	if code != 200 || r["deleted_receipts"].(float64) != 1 {
		t.Fatalf("forget %d %v", code, r)
	}
	for table, want := range map[string]int{"receipt": 1, "outcome": 1, "receipt_stack": 1, "receipt_latest": 1, "device": 1} {
		s.st.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n)
		if n != want {
			t.Errorf("%s has %d rows, want %d (only the other device's data should remain)", table, n, want)
		}
	}
	if c, _ := call(t, "GET", ts.URL+"/v1/me", nk, ""); c != 401 {
		t.Fatalf("deleted device key works: %d", c)
	}
}

func TestPreflightDurationSurvivesRotation(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	_, m := call(t, "POST", ts.URL+"/v1/devices/rotate", key, "")
	nk := m["device_key"].(string)
	s.notePreflight(nk)
	dev, _ := s.auth(nk)
	if _, ok := s.takePreflight(dev); !ok {
		t.Fatal("preflight timing should follow the device id across a rotation")
	}
}

func TestFeedbackTokenNotInTraffic(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	_, r := call(t, "POST", ts.URL+"/v1/receipts", register(t, ts.URL), `{"task_type":"writing","model":"mm","harness":"chatgpt","self_outcome":"unknown"}`)
	p := feedbackPath(t, r)
	http.Get(ts.URL + p)
	s.rec.flush()
	var n int
	s.st.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name LIKE 'traffic%'`).Scan(&n)
	rs, err := s.st.db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name LIKE 'traffic%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	for rs.Next() {
		var name string
		rs.Scan(&name)
		var hits int
		rows, err := s.st.db.Query(`SELECT * FROM ` + name)
		if err != nil {
			continue
		}
		cols, _ := rows.Columns()
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		for rows.Next() {
			rows.Scan(ptrs...)
			for _, v := range vals {
				if str, ok := v.(string); ok && strings.Contains(str, "fb_") {
					hits++
				}
			}
		}
		rows.Close()
		if hits > 0 {
			t.Fatalf("feedback token leaked into %s", name)
		}
	}
}
