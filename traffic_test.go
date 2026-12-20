package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func adminServer(t *testing.T, token string) (*httptest.Server, *Server) {
	t.Helper()
	st, err := openStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(Config{Origin: "https://ondorio.com", MinN: 1, AdminToken: token, TrafficDays: 90, TrustProxy: true}, st)
	s.write, s.read, s.newDv = newLimiter(1000, 1000), newLimiter(1, 3), newLimiter(1000, 1000) // read limiter: 3 burst => 429s
	var site fs.FS = fstest.MapFS{"index.html": {Data: []byte("<h1>hi</h1>")}}
	return httptest.NewServer(s.routes(site)), s
}

func hit(t *testing.T, method, url, ua, ip string, cookies ...*http.Cookie) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(""))
	req.Header.Set("User-Agent", ua)
	if ip != "" {
		req.Header.Set("X-Forwarded-For", ip)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func loginCookie(t *testing.T, base, token string) *http.Cookie {
	t.Helper()
	resp, err := http.Post(base+"/admin/login", "application/json", strings.NewReader(`{"token":"`+token+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == adminCookie {
			return c
		}
	}
	return nil
}

func TestAdminDisabledWithoutToken(t *testing.T) {
	ts, _ := adminServer(t, "")
	defer ts.Close()
	for _, p := range []string{"/admin", "/admin/api/traffic"} {
		if code, _ := hit(t, "GET", ts.URL+p, "x", ""); code != 404 {
			t.Fatalf("%s: want 404 got %d", p, code)
		}
	}
	if code, _ := hit(t, "POST", ts.URL+"/admin/login", "x", ""); code != 404 {
		t.Fatalf("login must 404 when disabled, got %d", code)
	}
}

func TestAdminAuth(t *testing.T) {
	ts, _ := adminServer(t, "s3cret-token")
	defer ts.Close()
	if code, _ := hit(t, "GET", ts.URL+"/admin/api/traffic", "x", ""); code != 401 {
		t.Fatalf("unauthenticated API must 401, got %d", code)
	}
	if loginCookie(t, ts.URL, "wrong") != nil {
		t.Fatal("wrong token must not log in")
	}
	c := loginCookie(t, ts.URL, "s3cret-token")
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("expected a hardened session cookie, got %+v", c)
	}
	if code, _ := hit(t, "GET", ts.URL+"/admin/api/traffic", "x", "", c); code != 200 {
		t.Fatalf("authenticated API got %d", code)
	}
	forged := &http.Cookie{Name: adminCookie, Value: "9999999999.deadbeef"}
	if code, _ := hit(t, "GET", ts.URL+"/admin/api/traffic", "x", "", forged); code != 401 {
		t.Fatalf("forged cookie must 401, got %d", code)
	}
	code, body := hit(t, "GET", ts.URL+"/admin", "x", "")
	if code != 200 || !strings.Contains(string(body), "Ondorio admin") {
		t.Fatalf("admin page: %d", code)
	}
}

func TestAdminLoginIsRateLimited(t *testing.T) {
	ts, _ := adminServer(t, "tok")
	defer ts.Close()
	var last int
	for i := 0; i < 8; i++ {
		resp, _ := http.Post(ts.URL+"/admin/login", "application/json", strings.NewReader(`{"token":"nope"}`))
		last = resp.StatusCode
		resp.Body.Close()
	}
	if last != 429 {
		t.Fatalf("expected 429 after repeated failures, got %d", last)
	}
}

func report(t *testing.T, ts *httptest.Server, c *http.Cookie, q string) map[string]any {
	t.Helper()
	code, body := hit(t, "GET", ts.URL+"/admin/api/traffic?range=1h&"+q, "x", "", c)
	if code != 200 {
		t.Fatalf("report %d: %s", code, body)
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func metrics(m map[string]any) map[string]any {
	return m["totals"].(map[string]any)["metrics"].(map[string]any)
}

func TestTrafficCountsEveryOutcome(t *testing.T) {
	ts, s := adminServer(t, "tok")
	defer ts.Close()
	c := loginCookie(t, ts.URL, "tok")
	browser := "Mozilla/5.0 (Macintosh) AppleWebKit/537.36 Chrome/125 Safari/537.36"
	hit(t, "GET", ts.URL+"/healthz", browser, "203.0.113.7")
	hit(t, "GET", ts.URL+"/healthz", browser, "203.0.113.7")
	hit(t, "GET", ts.URL+"/", "Googlebot/2.1", "198.51.100.1")
	hit(t, "GET", ts.URL+"/nope", "curl/8", "198.51.100.2")              // 404
	hit(t, "POST", ts.URL+"/healthz", "curl/8", "198.51.100.2")          // 405 rejected
	hit(t, "POST", ts.URL+"/v1/receipts", "ondorio-client", "192.0.2.9") // 401 rejected
	for i := 0; i < 6; i++ {                                             // read limiter (burst 3) -> 429s
		hit(t, "GET", ts.URL+"/v1/stats", "ondorio-client", "192.0.2.9")
	}
	hit(t, "GET", ts.URL+"/admin", "x", "", c) // must not count itself
	m := metrics(report(t, ts, c, ""))
	f := func(k string) int { return int(m[k].(float64)) }
	if f("requests") != 12 {
		t.Fatalf("requests=%d want 12 (admin excluded): %v", f("requests"), m)
	}
	if f("not_found") != 1 || f("server_error") != 0 {
		t.Fatalf("404/5xx wrong: %v", m)
	}
	if f("rejected") != 2+3 || f("rate_limited") != 3 { // 405 + 401 + three 429s
		t.Fatalf("rejected=%d rate_limited=%d: %v", f("rejected"), f("rate_limited"), m)
	}
	if f("agent_clients") != 7 || f("crawlers") != 1 || f("browsers") != 2 || f("scripts") != 2 {
		t.Fatalf("agent split wrong: %v", m)
	}
	if u := int(report(t, ts, c, "")["totals"].(map[string]any)["unique_clients"].(float64)); u != 4 {
		t.Fatalf("unique_clients=%d want 4", u)
	}
	if n := int(metrics(report(t, ts, c, "status=reject"))["requests"].(float64)); n != 5 {
		t.Fatalf("status=reject filter: %d", n)
	}
	if n := int(metrics(report(t, ts, c, "audience=crawler"))["requests"].(float64)); n != 1 {
		t.Fatalf("audience filter: %d", n)
	}
	if n := int(metrics(report(t, ts, c, "route=GET%20/v1/stats"))["requests"].(float64)); n != 6 {
		t.Fatalf("route filter: %d", n)
	}
	// the report is also consistent with the series
	var sum int
	for _, p := range report(t, ts, c, "interval=1m")["series"].([]any) {
		sum += int(p.(map[string]any)["requests"].(float64))
	}
	if sum != 12 {
		t.Fatalf("series sum %d", sum)
	}
	// privacy: no raw IP, query string or user agent text ends up in the database
	rows, _ := s.st.db.Query(`SELECT client FROM tr_client`)
	defer rows.Close()
	for rows.Next() {
		var cl string
		rows.Scan(&cl)
		if strings.Contains(cl, "203.0.113") || len(cl) != 16 && cl != overflowClient {
			t.Fatalf("client id looks wrong: %q", cl)
		}
	}
	var dump string
	s.st.db.QueryRow(`SELECT group_concat(path) FROM tr_path`).Scan(&dump)
	if strings.Contains(dump, "?") {
		t.Fatal("query strings must not be stored")
	}
}

func TestPathCapBoundsStorage(t *testing.T) {
	ts, s := adminServer(t, "tok")
	defer ts.Close()
	s.read = newLimiter(1000, 1000)
	for i := 0; i < pathCapPerHour+60; i++ {
		hit(t, "GET", fmt.Sprintf("%s/scan/%d", ts.URL, i), "curl/8", "198.51.100.3")
	}
	s.rec.flush()
	var n int
	s.st.db.QueryRow(`SELECT COUNT(DISTINCT path) FROM tr_path`).Scan(&n)
	if n > pathCapPerHour+1 {
		t.Fatalf("distinct paths %d exceed cap", n)
	}
}

func TestCSVAndEmptyReport(t *testing.T) {
	ts, _ := adminServer(t, "tok")
	defer ts.Close()
	c := loginCookie(t, ts.URL, "tok")
	if m := metrics(report(t, ts, c, "")); m["requests"].(float64) != 0 || m["p95_ms"] != nil {
		t.Fatalf("empty report should be zero with null latency: %v", m)
	}
	hit(t, "GET", ts.URL+"/healthz", "curl/8", "")
	code, body := hit(t, "GET", ts.URL+"/admin/api/traffic.csv?range=1h", "x", "", c)
	if code != 200 || !strings.HasPrefix(string(body), "interval_start_utc,requests") || !strings.Contains(string(body), ",1,1,0,") {
		t.Fatalf("csv: %d %q", code, body)
	}
}

func TestClassificationAndPercentiles(t *testing.T) {
	for ua, want := range map[string]string{"ondorio-client": "client", "Mozilla/5.0 Chrome/125": "browser", "Googlebot/2.1": "crawler",
		"curl/8.4": "script", "": "script", "Claude-User/1.0": "client"} {
		if _, kind := classifyAgent(ua); kind != want {
			t.Errorf("%q => %s want %s", ua, kind, want)
		}
	}
	for code, want := range map[int]string{200: "2xx", 304: "3xx", 404: "404", 429: "reject", 418: "4xx", 502: "5xx", 0: "aborted"} {
		if statusBucket(code) != want {
			t.Errorf("status %d => %s want %s", code, statusBucket(code), want)
		}
	}
	var lat [latBuckets]int64
	lat[3] = 100 // 25-50 ms
	if p := percentile(lat, .5, 40); p == nil || *p != 37.5 {
		t.Fatalf("p50 = %v", p)
	}
	if percentile([latBuckets]int64{}, .5, 0) != nil {
		t.Fatal("empty histogram must give nil")
	}
}

func TestChannelsRefAndReferrer(t *testing.T) {
	ts, s := adminServer(t, "tok")
	defer ts.Close()
	c := loginCookie(t, ts.URL, "tok")
	browser := "Mozilla/5.0 (Macintosh) AppleWebKit/537.36 Chrome/125 Safari/537.36"
	get := func(path, ua, ip, referer string) {
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		req.Header.Set("User-Agent", ua)
		req.Header.Set("X-Forwarded-For", ip)
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	get("/?ref=HN", browser, "203.0.113.1", "")
	get("/?ref=hn", browser, "203.0.113.2", "")
	get("/?ref=hn", browser, "203.0.113.2", "") // same visitor again
	get("/?ref=hn", "Googlebot/2.1", "198.51.100.1", "")
	get("/?ref=we%20ird<script>", browser, "203.0.113.3", "")
	get("/", browser, "203.0.113.4", "https://news.ycombinator.com/item?id=1&secret=x")
	get("/", browser, "203.0.113.5", "") // direct: not listed
	get("/healthz?ref=hn", browser, "203.0.113.6", "")
	s.rec.flush()
	rep := report(t, ts, c, "")
	ch, _ := rep["channels"].([]any)
	got := map[string][3]int{}
	for _, x := range ch {
		m := x.(map[string]any)
		got[m["source"].(string)] = [3]int{int(m["page_views"].(float64)), int(m["visitors"].(float64)), int(m["other_views"].(float64))}
	}
	if got["ref:hn"] != [3]int{3, 2, 1} {
		t.Fatalf("ref:hn=%v all=%v", got["ref:hn"], got)
	}
	if got["via:news.ycombinator.com"] != [3]int{1, 1, 0} {
		t.Fatalf("referrer host missing: %v", got)
	}
	if got["ref:weirdscript"] == [3]int{} {
		t.Fatalf("ref not sanitized: %v", got)
	}
	if len(got) != 3 {
		t.Fatalf("unexpected channels (healthz/direct must not count): %v", got)
	}
}

func TestMCPCallsAreCountedByToolAndResult(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	rpc := func(body string) { call(t, "POST", ts.URL+"/mcp", "", body) }
	rpc(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	rpc(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	rpc(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ondorio_receipt","arguments":{}}}`) // no key: a tool error, still HTTP 200
	rpc(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ondorio_classify","arguments":{"text":"fix a bug"}}}`)
	rpc(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"SECRET-caller-text","arguments":{}}}`)
	s.rec.flush()
	got := map[string]int{}
	rs, err := s.st.db.Query(`SELECT path||'/'||outcome, SUM(requests) FROM tr_path WHERE path LIKE 'mcp:%' GROUP BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rs.Next() {
		var k string
		var n int
		rs.Scan(&k, &n)
		got[k] = n
	}
	for k, want := range map[string]int{"mcp:initialize/2xx": 1, "mcp:tools/list/2xx": 1, "mcp:tools/call:ondorio_receipt/reject": 1, "mcp:tools/call:ondorio_classify/2xx": 1, "mcp:tools/call:unknown/reject": 1} {
		if got[k] != want {
			t.Errorf("%s: got %d want %d (all: %v)", k, got[k], want, got)
		}
	}
	for k := range got {
		if strings.Contains(k, "SECRET") {
			t.Errorf("caller text leaked into metrics: %s", k)
		}
	}
}
