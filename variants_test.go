package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func post(t *testing.T, url, key, body string) (int, map[string]any) {
	t.Helper()
	return call(t, "POST", url, key, body)
}

func codeCard(sub, files, loc, model string) string {
	return fmt.Sprintf(`{"v":2,"variant":"code","task_type":"refactor","subtype":%q,"scope":{"files":%q,"loc":%q,"layers":["backend","tests"],"had_tests":true},"stack":["go"],"model":%q,"harness":"claude-code","duration_s":300,"cost_usd_est":1.0,"approach":["plan-first"],"self_outcome":"success"}`, sub, files, loc, model)
}

func TestCardClassification(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	if code, m := post(t, ts.URL+"/v1/receipts", key, codeCard("extract-or-split", "2-3", "100-399", "model-a")); code != 201 {
		t.Fatalf("code card with scope and no size should be accepted (size derived): %d %v", code, m)
	}
	// legacy v1 card (no variant/subtype/scope) keeps working and is treated as code
	if code, m := post(t, ts.URL+"/v1/receipts", key, card); code != 201 {
		t.Fatalf("legacy v1 card: %d %v", code, m)
	}
	general := `{"v":2,"task_type":"writing","subtype":"summarize","scope":{"input":"10k-50k","output":"short-text"},"model":"model-a","harness":"chat","self_outcome":"success","approach":["format-specified","sources-provided"]}`
	if code, m := post(t, ts.URL+"/v1/receipts", key, general); code != 201 {
		t.Fatalf("general card (default variant, no stack): %d %v", code, m)
	}
	bad := map[string]string{
		"subtype from another task":  strings.Replace(codeCard("extract-or-split", "2-3", "20-99", "m"), `"refactor"`, `"bugfix"`, 1),
		"unknown subtype":            codeCard("make-it-nicer", "2-3", "20-99", "m"),
		"bad files bucket":           codeCard("dedupe", "7", "20-99", "m"),
		"general tag on code":        strings.Replace(codeCard("dedupe", "1", "1-19", "m"), `"plan-first"`, `"role-given"`, 1),
		"code scope on general":      strings.Replace(general, `"input":"10k-50k"`, `"files":"1"`, 1),
		"writing is not a code task": strings.Replace(codeCard("dedupe", "1", "1-19", "m"), `"refactor"`, `"writing"`, 1),
		"no size and no scope":       `{"v":2,"variant":"code","task_type":"refactor","stack":["go"],"model":"m","harness":"h","self_outcome":"success"}`,
		"code needs a stack":         strings.Replace(codeCard("dedupe", "1", "1-19", "m"), `"stack":["go"]`, `"stack":[]`, 1),
	}
	for name, body := range bad {
		if code, _ := post(t, ts.URL+"/v1/receipts", key, body); code != 400 {
			t.Errorf("%s: want 400 got %d", name, code)
		}
	}
}

func TestPreflightGetsMorePreciseAndFallsBack(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	post(t, ts.URL+"/v1/receipts", key, codeCard("extract-or-split", "2-3", "100-399", "model-a"))
	post(t, ts.URL+"/v1/receipts", key, codeCard("rename-or-move", "31+", "1500+", "model-b"))
	level := func(q string) (string, string) {
		_, m := call(t, "GET", ts.URL+"/v1/preflight?"+q, "", "")
		mt, _ := m["match"].(map[string]any)
		if mt == nil {
			return "", ""
		}
		top, _ := m["models"].([]any)[0].(map[string]any)["model"].(string)
		return mt["level"].(string), top
	}
	if lv, rec := level("variant=code&task_type=refactor&subtype=extract-or-split&files=2-3&stack=go"); lv != "task+subtype+stack+scope" || rec != "model-a" {
		t.Fatalf("exact match: %q %q", lv, rec)
	}
	if lv, rec := level("variant=code&task_type=refactor&subtype=rename-or-move"); lv != "task+subtype" || rec != "model-b" {
		t.Fatalf("subtype-only: %q %q", lv, rec)
	}
	// a subtype nobody has reported falls back to the whole task, and says so
	if lv, _ := level("variant=code&task_type=refactor&subtype=dedupe&files=1&stack=go"); lv != "task+stack" && lv != "task" {
		t.Fatalf("fallback level: %q", lv)
	}
	if lv, _ := level("variant=code&task_type=refactor&subtype=dedupe"); lv != "task" {
		t.Fatalf("fallback to task: %q", lv)
	}
	// variants never mix: a general query for a code category is rejected
	if code, _ := call(t, "GET", ts.URL+"/v1/preflight?variant=normal&task_type=refactor", "", ""); code != 400 {
		t.Fatalf("general/refactor should be 400, got %d", code)
	}
}

func TestNormalOutcomesAndLeaderboard(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	mk := func(model string) string {
		_, m := post(t, ts.URL+"/v1/receipts", key, fmt.Sprintf(`{"v":2,"task_type":"writing","subtype":"draft","scope":{"input":"<1k"},"model":%q,"harness":"chat","self_outcome":"success"}`, model))
		return m["receipt_id"].(string)
	}
	good, bad := mk("model-a"), mk("model-b")
	if code, m := post(t, ts.URL+"/v1/outcomes", key, fmt.Sprintf(`{"receipt_id":%q,"source":"agent","accepted":true,"edited":0.1,"reused":true}`, good)); code != 201 {
		t.Fatalf("general outcome: %d %v", code, m)
	}
	post(t, ts.URL+"/v1/outcomes", key, fmt.Sprintf(`{"receipt_id":%q,"source":"agent","accepted":false}`, bad))
	_, lb := call(t, "GET", ts.URL+"/v1/leaderboard?variant=normal&task_type=writing&subtype=draft", "", "")
	models := lb["models"].([]any)
	if len(models) != 2 || models[0].(map[string]any)["model"] != "model-a" {
		t.Fatalf("accepted output must outrank a rejected one: %v", models)
	}
	if code, _ := post(t, ts.URL+"/v1/outcomes", key, fmt.Sprintf(`{"receipt_id":%q,"source":"agent","edited":1.5}`, good)); code != 400 {
		t.Fatalf("edited out of range must be 400, got %d", code)
	}
}

func get(t *testing.T, url, ua string) (int, string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", ua)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

const googlebot = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"

func TestCrawlablePagesAndSitemap(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	s.cfg.IndexMinN = 1
	s.cfg.GSCToken = "abcdefghijklmnopqrstuvwxyz012345"
	s.cfg.GSCFile = "google0123456789abcdef.html"
	ts.Config.Handler = s.routes(testSite())
	code, body, _ := get(t, ts.URL+"/taxonomy", googlebot)
	if code != 200 || !strings.Contains(body, `content="index,follow`) || !strings.Contains(body, `rel="canonical" href="https://ondorio.com/taxonomy"`) ||
		!strings.Contains(body, "BreadcrumbList") || !strings.Contains(body, `content="abcdefghijklmnopqrstuvwxyz012345"`) ||
		!strings.Contains(body, `id="code"`) || !strings.Contains(body, `id="normal"`) || !strings.Contains(body, "Extract Or Split") && !strings.Contains(strings.ToLower(body), "extract or split") {
		t.Fatalf("taxonomy page: %d\n%s", code, body[:min(len(body), 900)])
	}
	// no data yet: there is no result page and it is not in the sitemap
	if code, _, _ := get(t, ts.URL+"/code/refactor/extract-or-split", googlebot); code != 404 {
		t.Fatalf("empty cell must 404: %d", code)
	}
	_, sm, _ := get(t, ts.URL+"/sitemap.xml", googlebot)
	if strings.Contains(sm, "extract-or-split") || !strings.Contains(sm, "https://ondorio.com/trust</loc>") || !strings.Contains(sm, "/taxonomy</loc>") {
		t.Fatalf("sitemap before data:\n%s", sm)
	}
	key := register(t, ts.URL)
	post(t, ts.URL+"/v1/receipts", key, codeCard("extract-or-split", "2-3", "100-399", "model-a"))
	s.cache = map[string]cacheEnt{}
	_, body, _ = get(t, ts.URL+"/code/refactor/extract-or-split", googlebot)
	if !strings.Contains(body, `content="index,follow`) || !strings.Contains(body, "model-a") {
		t.Fatalf("cell with data must be indexable and show the model:\n%s", body[:min(len(body), 900)])
	}
	_, sm, _ = get(t, ts.URL+"/sitemap.xml", googlebot)
	if !strings.Contains(sm, "/code/refactor/extract-or-split</loc>") || !strings.Contains(sm, "<lastmod>") || !strings.Contains(sm, "/code/refactor</loc>") {
		t.Fatalf("sitemap after data:\n%s", sm)
	}
	if code, js, _ := get(t, ts.URL+"/code/refactor/extract-or-split.json", googlebot); code != 200 || !strings.Contains(js, `"subtype":"extract-or-split"`) {
		t.Fatalf("json twin: %d %s", code, js)
	}
	if code, _, _ := get(t, ts.URL+"/code/nonsense", googlebot); code != 404 {
		t.Fatalf("unknown category: %d", code)
	}
	if code, body, _ := get(t, ts.URL+"/google0123456789abcdef.html", googlebot); code != 200 || !strings.Contains(body, "google-site-verification: google0123456789abcdef.html") {
		t.Fatalf("GSC file: %d %q", code, body)
	}
	if _, home, _ := get(t, ts.URL+"/", googlebot); !strings.Contains(home, `name="google-site-verification" content="abcdefghijklmnopqrstuvwxyz012345"`) {
		t.Fatalf("home: %s", home)
	}
}

func TestCrawlersAreNeverRateLimited(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	for i := 0; i < 120; i++ {
		if code, _, _ := get(t, ts.URL+"/taxonomy", googlebot); code != 200 {
			t.Fatalf("request %d got %d", i, code)
		}
	}
}
