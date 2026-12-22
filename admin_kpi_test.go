package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

// openAdminServer is an admin-enabled server with generous rate limits (adminServer keeps the read limiter tight on purpose).
func openAdminServer(t *testing.T, minN int) (*httptest.Server, *Server) {
	t.Helper()
	st, err := openStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(Config{Origin: "https://ondorio.com", MinN: minN, AdminToken: "tok", TrafficDays: 90, TrustProxy: true}, st)
	s.write, s.read, s.newDv = newLimiter(1000, 1000), newLimiter(1000, 1000), newLimiter(1000, 1000)
	var site fs.FS = fstest.MapFS{"index.html": {Data: []byte("<h1>hi</h1>")}}
	return httptest.NewServer(s.routes(site)), s
}

func adminGet(t *testing.T, ts *httptest.Server, path string) map[string]any {
	t.Helper()
	code, body := hit(t, "GET", ts.URL+path, "x", "", loginCookie(t, ts.URL, "tok"))
	if code != 200 {
		t.Fatalf("%s: %d %s", path, code, body)
	}
	var d map[string]any
	if err := json.Unmarshal(body, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestProductLastHourRange(t *testing.T) {
	ts, s := openAdminServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	rcpt(t, ts.URL, key, "feature", "m-a", []string{"go"}, true) // now
	dev, _ := s.st.deviceByHash(hashKey(key))
	old := &Card{}
	strictJSON([]byte(codeCard("dedupe", "2-3", "20-99", "model-a")), old)
	old.OccurredAt = time.Now().Add(-3 * 24 * time.Hour).UTC().Format(time.RFC3339) // three days ago
	if _, e := s.doReceipt(dev, old); e != nil {
		t.Fatal(e)
	}

	h1 := adminGet(t, ts, "/admin/api/product?range=1h")
	if n := h1["totals"].(map[string]any)["accepted"].(float64); n != 1 {
		t.Fatalf("last hour should hold only the receipt from now, got %v", n)
	}
	if b := h1["bucket"].(map[string]any); b["seconds"].(float64) != 300 {
		t.Fatalf("last hour uses 5-minute buckets: %v", b)
	}
	if tl := h1["timeline"].([]any); len(tl) != 1 || len(tl[0].(map[string]any)["t"].(string)) != len("2006-01-02T15:04") {
		t.Fatalf("timeline: %v", h1["timeline"])
	}
	d7 := adminGet(t, ts, "/admin/api/product?range=7d")
	if n := d7["totals"].(map[string]any)["accepted"].(float64); n != 2 {
		t.Fatalf("7d should hold both: %v", n)
	}
	if b := d7["bucket"].(map[string]any); b["seconds"].(float64) != 86400 {
		t.Fatalf("7d uses day buckets: %v", b)
	}
	if b := adminGet(t, ts, "/admin/api/product?range=6h")["bucket"].(map[string]any); b["seconds"].(float64) != 3600 {
		t.Fatalf("6h uses hour buckets: %v", b)
	}
	if adminGet(t, ts, "/admin/api/product?range=bogus")["range"] != "30d" {
		t.Fatal("unknown range falls back to 30d")
	}
	if adminGet(t, ts, "/admin/api/traffic?range=1h")["window"] == nil {
		t.Fatal("traffic last hour")
	}
}

func TestGrowthBacklogAndFeedback(t *testing.T) {
	ts, s := openAdminServer(t, 1)
	defer ts.Close()
	k1, k2 := register(t, ts.URL), register(t, ts.URL)
	register(t, ts.URL) // a device that never sends anything
	id := rcpt(t, ts.URL, k1, "feature", "m-a", []string{"go"}, true)
	call(t, "POST", ts.URL+"/v1/receipts", k1, `{"v":1,"task_type":"bugfix","model":"m-a","harness":"h1","self_outcome":"unknown"}`) // no outcome: backlog
	_, nr := call(t, "POST", ts.URL+"/v1/receipts", k2, `{"task_type":"writing","model":"m-b","harness":"chatgpt","self_outcome":"unknown"}`)
	_ = id
	// answer the feedback link once, as a person would
	resp, err := http.PostForm(ts.URL+feedbackPath(t, nr), url.Values{"answer": {"up"}, "edited": {"0.25"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	d := adminGet(t, ts, "/admin/api/product?range=24h")
	g := d["growth"].(map[string]any)
	if g["new_devices"].(float64) != 3 || g["activated"].(float64) != 2 || g["ever_sent"].(float64) != 2 || g["dau"].(float64) != 2 || g["wau"].(float64) != 2 {
		t.Fatalf("growth: %v", g)
	}
	if g["time_to_first_receipt_min_p50"] == nil || len(g["new_devices_series"].([]any)) == 0 {
		t.Fatalf("growth timing/series: %v", g)
	}
	bl := d["backlog"].(map[string]any)
	if bl["total"].(float64) != 1 { // only the bugfix receipt waits: the other two have an outcome (the person's answer counts)
		t.Fatalf("backlog: %v", bl)
	}
	fb := d["feedback"].(map[string]any)
	if fb["issued"].(float64) != 1 || fb["answered"].(float64) != 1 || fb["useful"].(float64) != 1 || fb["not_useful"].(float64) != 0 || fb["avg_edited"].(float64) != 0.25 {
		t.Fatalf("feedback: %v", fb)
	}
	if d["previous"] == nil || d["previous"].(map[string]any)["new_devices"] == nil {
		t.Fatalf("previous period needs new_devices: %v", d["previous"])
	}
	if d["published"].(map[string]any)["task_pages"] == nil {
		t.Fatalf("published: %v", d["published"])
	}
	_ = s
}

func TestAnswerQualityIsCountedNotMixedIntoMCPTools(t *testing.T) {
	ts, s := openAdminServer(t, 1)
	defer ts.Close()
	rcpt(t, ts.URL, register(t, ts.URL), "feature", "m-a", []string{"go"}, true)
	for i := 0; i < 2; i++ {
		getJSON(t, ts.URL+"/v1/preflight?task_type=docs&variant=code") // no data
	}
	getJSON(t, ts.URL+"/v1/preflight?task_type=feature&variant=code")                    // data (low confidence)
	mcpCall(t, ts.URL, "", "ondorio_preflight", `{"task_type":"docs","variant":"code"}`) // empty, over MCP
	getJSON(t, ts.URL+"/v1/preflight?task_type=nope")                                    // invalid: not an answer
	s.rec.flush()
	d := adminGet(t, ts, "/admin/api/traffic?range=1h")
	got := map[string]float64{}
	for _, r := range d["answers"].([]any) {
		m := r.(map[string]any)
		got[m["confidence"].(string)] = m["answers"].(float64)
	}
	if got["none"] != 3 || got["single_report"] != 1 || got["low"] != 0 || got["medium"] != 0 || got["high"] != 0 {
		t.Fatalf("answers: %v", got)
	}
	for _, r := range d["mcp"].([]any) {
		if n := r.(map[string]any)["name"].(string); len(n) >= 6 && n[:6] == "answer" {
			t.Fatalf("answer counters must not show up as MCP tools: %v", d["mcp"])
		}
	}
}
