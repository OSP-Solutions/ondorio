package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

func classify(t *testing.T, base, body string) map[string]any {
	t.Helper()
	code, m := call(t, "POST", base+"/v1/classify", "", body)
	if code != 200 {
		t.Fatalf("classify %d %v", code, m)
	}
	return m
}

func TestClassifier(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	cases := []struct{ text, variant, task, sub string }{
		{"Extract the payment logic from the checkout controller into its own module and split the big file", "code", "refactor", "extract-or-split"},
		{"Fix the NullPointerException crash in the login handler, stack trace attached", "code", "bugfix", "crash-or-exception"},
		{"Add a GraphQL endpoint for listing invoices in our Django backend", "code", "feature", "api-endpoint"},
		{"Write Playwright e2e tests for the signup flow", "code", "test", "end-to-end"},
		{"Upgrade from React 17 to React 18 and bump the framework", "code", "migration", "framework-upgrade"},
		{"Set up GitHub Actions pipeline to run lint and deploy", "code", "infra", "ci-cd"},
		{"Summarize this 40 page report into key points for the board", "normal", "writing", "summarize"},
		{"Draft a polite reply to a customer complaint about late delivery", "normal", "support", "reply-draft"},
		{"Compare three project management tools and tell me which is better for a small team", "normal", "research", "compare-options"},
		{"Translate this product description into Spanish and localize it", "normal", "translation", "translate"},
		{"Classify these 500 support tickets by sentiment", "normal", "data", "classify-label"},
		{"Write a meeting minutes template with action items", "normal", "operations", "meeting-notes"},
	}
	for _, c := range cases {
		b, _ := json.Marshal(map[string]any{"text": c.text})
		m := classify(t, ts.URL, string(b))
		if m["variant"] != c.variant || m["task_type"] != c.task || m["subtype"] != c.sub {
			t.Errorf("%q -> %v/%v/%v (conf %v), want %v/%v/%v", c.text, m["variant"], m["task_type"], m["subtype"], m["confidence"], c.variant, c.task, c.sub)
		}
		if m["instructions_present"] != false {
			t.Error("envelope missing")
		}
	}
	// counts become scope buckets, stack is detected
	m := classify(t, ts.URL, `{"text":"Refactor the TypeScript service to dedupe the duplicate code","files_changed":7,"lines_changed":240}`)
	sc := m["scope"].(map[string]any)
	if sc["files"] != "4-10" || sc["loc"] != "100-399" {
		t.Errorf("scope buckets wrong: %v", sc)
	}
	if st := m["stack"].([]any); len(st) != 1 || st[0] != "typescript" {
		t.Errorf("stack: %v", st)
	}
	// the returned preflight params must be accepted by preflight itself
	pf := m["preflight_params"].(map[string]any)
	q := "variant=" + pf["variant"].(string) + "&task_type=" + pf["task_type"].(string)
	if code, _ := call(t, "GET", ts.URL+"/v1/preflight?"+q, "", ""); code != 200 {
		t.Errorf("preflight rejected classifier output: %d", code)
	}
	// rejects too-short and too-long text, unknown fields
	for _, b := range []string{`{"text":"hi"}`, `{"text":"` + strings.Repeat("a", 501) + `"}`, `{"text":"fix bug","extra":1}`} {
		if code, _ := call(t, "POST", ts.URL+"/v1/classify", "", b); code != 400 {
			t.Errorf("want 400 for %.30s got %d", b, code)
		}
	}
	// nothing recognisable: low confidence, still valid output
	m = classify(t, ts.URL, `{"text":"qwerty zxcv asdf"}`)
	if m["confidence"] != "none" {
		t.Errorf("gibberish confidence: %v", m["confidence"])
	}
}

func TestContextDimensionsAndNormalAlias(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	card := `{"v":2,"variant":"general","task_type":"writing","subtype":"summarize","scope":{"input":"10k-50k","output":"short-text","spec":"clear","grounding":"provided","audience":"team"},"model":"model-a","harness":"chat","self_outcome":"success"}`
	code, m := call(t, "POST", ts.URL+"/v1/receipts", key, card)
	if code != 201 {
		t.Fatalf("legacy 'general' variant must still be accepted: %d %v", code, m)
	}
	id := m["receipt_id"].(string)
	call(t, "POST", ts.URL+"/v1/outcomes", key, `{"receipt_id":"`+id+`","source":"agent","accepted":true}`)
	// context-specific match is most specific and is reported
	_, p := call(t, "GET", ts.URL+"/v1/preflight?variant=normal&task_type=writing&subtype=summarize&spec=clear&grounding=provided", "", "")
	lvl := p["match"].(map[string]any)["level"].(string)
	if !strings.Contains(lvl, "context") {
		t.Errorf("expected context in match level, got %q", lvl)
	}
	// a context nobody has still backs off to broader data
	_, p = call(t, "GET", ts.URL+"/v1/preflight?variant=normal&task_type=writing&subtype=summarize&spec=vague", "", "")
	if lvl := p["match"].(map[string]any)["level"].(string); strings.Contains(lvl, "context") || len(p["models"].([]any)) == 0 {
		t.Errorf("should back off from unmatched context, got %v", p["match"])
	}
	// code cannot carry normal-only context
	if code, _ := call(t, "GET", ts.URL+"/v1/preflight?variant=code&task_type=refactor&grounding=none", "", ""); code != 400 {
		t.Errorf("grounding on code should be 400, got %d", code)
	}
	if code, _ := call(t, "GET", ts.URL+"/v1/preflight?variant=normal&task_type=writing&spec=bogus", "", ""); code != 400 {
		t.Errorf("bad spec should be 400, got %d", code)
	}
}

func TestModePagesAndRedirects(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, want := range map[string][2]string{
		"/code-mode": {"200", ""}, "/normal-mode": {"200", ""},
		"/prompts": {"301", "/taxonomy#normal"}, "/code": {"301", "/taxonomy#code"}, "/leaderboard/refactor/go": {"301", "/code/refactor"}, "/prompts/writing/summarize": {"301", "/normal/writing/summarize"},
		"/code-mode.html": {"301", "/code-mode"}, "/index.html": {"301", "/"},
	} {
		resp, err := noFollow.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if strconv.Itoa(resp.StatusCode) != want[0] || (want[1] != "" && resp.Header.Get("Location") != want[1]) {
			t.Errorf("%s: got %d -> %q, want %v", path, resp.StatusCode, resp.Header.Get("Location"), want)
		}
	}
	resp, _ := http.Get(ts.URL + "/sitemap.xml")
	b, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(b), "/code-mode") || !strings.Contains(string(b), "/normal-mode") {
		t.Error("sitemap must list both mode pages")
	}
}

func TestAnalyticsOnlyWhenConfigured(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	fetch := func(path string) (string, string) {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b), resp.Header.Get("Content-Security-Policy")
	}
	body, csp := fetch("/")
	if strings.Contains(body, "consent.js") || strings.Contains(csp, "googletagmanager") || strings.Contains(csp, "google-analytics") || !strings.Contains(csp, "script-src 'self';") {
		t.Fatal("analytics must be fully off without ONDORIO_GA_ID")
	}
	s.cfg.GAID = "not-an-id" // invalid IDs are ignored, never injected
	if body, _ = fetch("/"); strings.Contains(body, "consent.js") {
		t.Fatal("invalid GA id must not be injected")
	}
	s.cfg.GAID = "G-TEST123456"
	for _, path := range []string{"/", "/code-mode", "/normal-mode", "/docs", "/trust", "/taxonomy"} {
		body, csp = fetch(path)
		if !strings.Contains(body, `<script src="/consent.js" data-ga="G-TEST123456" defer></script>`) {
			t.Errorf("%s: consent script missing", path)
		}
		if !strings.Contains(csp, "script-src 'self' https://www.googletagmanager.com") || strings.Contains(csp, "unsafe-eval") {
			t.Errorf("%s: unexpected CSP %q", path, csp)
		}
	}
	// the API never gets the script
	if body, _ = fetch("/v1/stats"); strings.Contains(body, "consent.js") {
		t.Error("API responses must not be modified")
	}
}

// A topic word must not outvote an explicit fix/bug verb: "fix the login bug" is a bugfix, not a new auth feature.
func TestFixVerbBeatsTopicWord(t *testing.T) {
	s := &Server{}
	for text, want := range map[string]string{
		"fix the login bug in my react app":       "bugfix",
		"fix a bug in my React app":               "bugfix",
		"the login page crashes with a TypeError": "bugfix",
		"add login with google to the app":        "feature",
		"add dark mode to the settings page":      "feature",
		"refactor the payments module":            "refactor",
	} {
		v, e := s.doClassify(classifyReq{Text: text})
		if e != nil {
			t.Fatal(e)
		}
		got := ""
		if m, ok := v.(map[string]any); ok {
			got, _ = m["task_type"].(string)
		}
		if got != want {
			t.Errorf("%q classified as %q, want %q (%v)", text, got, want, v)
		}
	}
}

// A first receipt with a code task type and no variant must work (it was rejected with a message about normal-mode types),
// and an explicit wrong variant must say what to send instead.
func TestReceiptWithoutVariantInfersCode(t *testing.T) {
	ts, _ := testServer(t, 3)
	defer ts.Close()
	key := register(t, ts.URL)
	code, m := call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"bugfix","model":"gpt-5","harness":"cursor","self_outcome":"success"}`)
	if code != 201 {
		t.Fatalf("code task type without variant: %d %v", code, m)
	}
	code, m = call(t, "POST", ts.URL+"/v1/receipts", key, `{"task_type":"writing","model":"gpt-5","harness":"chatgpt","self_outcome":"success"}`)
	if code != 201 {
		t.Fatalf("normal task type without variant: %d %v", code, m)
	}
	code, m = call(t, "POST", ts.URL+"/v1/receipts", key, `{"variant":"normal","task_type":"bugfix","model":"gpt-5","harness":"cursor","self_outcome":"success"}`)
	msg, _ := m["error"].(string)
	if code != 400 || !strings.Contains(msg, `"variant":"code"`) {
		t.Fatalf("explicit wrong variant should say what to send: %d %q", code, msg)
	}
}

// The importer classifies first prompts with its own coarse keyword rules (client/import.js). testdata/classify-parity.json is the
// shared set of sentences: here the server must get every one right, and client/test/parity.test.js checks that the importer
// either agrees or says "unclassified", and never contradicts.
func TestClassifierParityFixture(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	b, err := os.ReadFile("testdata/classify-parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Text, Variant, Task string }
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		body, _ := json.Marshal(map[string]string{"text": c.Text})
		m := classify(t, ts.URL, string(body))
		if m["variant"] != c.Variant || m["task_type"] != c.Task {
			t.Errorf("%q: server says %v/%v, fixture says %s/%s", c.Text, m["variant"], m["task_type"], c.Variant, c.Task)
		}
	}
}
