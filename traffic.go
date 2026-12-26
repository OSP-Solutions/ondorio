package main

// Request accounting for the admin view (see admin.go).
//
// Every request that reaches the Go server is counted by a middleware: status code,
// bytes, latency, route, method and a coarse client kind. Counts are aggregated in memory,
// flushed to SQLite every few seconds and kept as:
//
//	tr_minute  minute x route x method x status x agent   (requests, bytes, latency sum/max/histogram)
//	tr_path    hour x path x outcome                      (capped per hour)
//	tr_client  hour x daily-rotating client hash          (capped per hour)
//	tr_chan    hour x source (?ref= tag or referrer host) x audience kind (page views; capped per hour)
//
// Raw IP addresses and query strings are never stored: clients are a salted, daily-rotating hash.
// What this cannot see: requests that never reach this process (Caddy answering 502 while Ondorio is
// down, TLS failures, port scans).

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var latEdges = []int{5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000} // ms; one more open bucket on top

const (
	latBuckets      = 11
	pathCapPerHour  = 500
	clientCapPerHr  = 20000
	overflowPath    = "(other)"
	overflowClient  = "(overflow)"
	chanCapPerHour  = 100
	trafficSchemaV1 = `
CREATE TABLE IF NOT EXISTS tr_minute(
  minute INTEGER NOT NULL, grp TEXT NOT NULL, method TEXT NOT NULL, status INTEGER NOT NULL, agent TEXT NOT NULL,
  requests INTEGER NOT NULL DEFAULT 0, bytes_out INTEGER NOT NULL DEFAULT 0, dur_sum INTEGER NOT NULL DEFAULT 0, dur_max INTEGER NOT NULL DEFAULT 0,
  l0 INTEGER NOT NULL DEFAULT 0, l1 INTEGER NOT NULL DEFAULT 0, l2 INTEGER NOT NULL DEFAULT 0, l3 INTEGER NOT NULL DEFAULT 0,
  l4 INTEGER NOT NULL DEFAULT 0, l5 INTEGER NOT NULL DEFAULT 0, l6 INTEGER NOT NULL DEFAULT 0, l7 INTEGER NOT NULL DEFAULT 0,
  l8 INTEGER NOT NULL DEFAULT 0, l9 INTEGER NOT NULL DEFAULT 0, l10 INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(minute, grp, method, status, agent)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tr_path(
  hour INTEGER NOT NULL, path TEXT NOT NULL, outcome TEXT NOT NULL, requests INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(hour, path, outcome)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tr_client(
  hour INTEGER NOT NULL, client TEXT NOT NULL, agent TEXT NOT NULL, requests INTEGER NOT NULL DEFAULT 0,
  not_found INTEGER NOT NULL DEFAULT 0, rejects INTEGER NOT NULL DEFAULT 0, errors INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(hour, client)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tr_meta(k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS tr_chan(
  hour INTEGER NOT NULL, source TEXT NOT NULL, kind TEXT NOT NULL, requests INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(hour, source, kind)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tr_chan_v(
  hour INTEGER NOT NULL, source TEXT NOT NULL, client TEXT NOT NULL,
  PRIMARY KEY(hour, source, client)) WITHOUT ROWID;
`
)

// Status codes meaning "the server refused this request" (404/410 are counted on their own).
var rejectCodes = []int{400, 401, 403, 405, 406, 408, 411, 413, 414, 415, 421, 429, 431, 451}

func statusBucket(s int) string {
	switch {
	case s == 0 || s == 499:
		return "aborted"
	case s >= 200 && s < 300:
		return "2xx"
	case s >= 300 && s < 400:
		return "3xx"
	case s == 404 || s == 410:
		return "404"
	case s >= 400 && s < 500:
		for _, c := range rejectCodes {
			if c == s {
				return "reject"
			}
		}
		return "4xx"
	case s >= 500:
		return "5xx"
	}
	return "other"
}

func latBucket(ms int) int {
	for i, e := range latEdges {
		if ms <= e {
			return i
		}
	}
	return len(latEdges)
}

// ---------------------------------------------------------------- agents

type agentRule struct {
	name, kind string
	re         *regexp.Regexp
}

func rule(name, kind, pat string) agentRule {
	return agentRule{name, kind, regexp.MustCompile("(?i)" + pat)}
}

var agentRules = []agentRule{
	rule("Ondorio client", "client", `^ondorio-client`),
	rule("Claude / Anthropic", "client", `claude|anthropic`),
	rule("Directory / health check", "crawler", `health-?check|glama|smithery|probe`), // before the tools rule: many say "mcp" too
	rule("MCP / agent tools", "client", `mcp|cursor|codex|copilot|windsurf|cline|aider|openai-mcp`),
	rule("Googlebot", "crawler", `googlebot|google-inspectiontool|googleother`),
	rule("Bingbot", "crawler", `bingbot|msnbot`),
	rule("OpenAI (GPTBot)", "crawler", `gptbot|chatgpt-user|oai-searchbot`),
	rule("PerplexityBot", "crawler", `perplexity`),
	rule("Applebot", "crawler", `applebot`),
	rule("Ahrefs / Semrush", "crawler", `ahrefs|semrush|mj12|dotbot`),
	rule("Meta / Facebook", "crawler", `facebookexternalhit|meta-externalagent`),
	rule("Other crawler", "crawler", `bot|crawl|spider|slurp|archive\.org|bytespider|ccbot`),
	rule("Uptime monitor", "crawler", `uptime|pingdom|statuscake|monitor`),
	rule("Script / HTTP library", "script", `curl|wget|python|go-http|java/|axios|okhttp|libwww|httpclient|node|undici|aiohttp|requests`),
	rule("Browser", "browser", `mozilla|opera|safari`),
}

func classifyAgent(ua string) (name, kind string) {
	if ua == "" {
		return "(no user agent)", "script"
	}
	for _, r := range agentRules {
		if r.re.MatchString(ua) {
			return r.name, r.kind
		}
	}
	return "Other", "script"
}

// agentsOfKind lists agent names for a kind, for SQL filters.
func agentsOfKind(kind string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range agentRules {
		if r.kind == kind && !seen[r.name] {
			out = append(out, r.name)
			seen[r.name] = true
		}
	}
	if kind == "script" {
		out = append(out, "(no user agent)", "Other")
	}
	return out
}

// ---------------------------------------------------------------- recorder

type cell struct {
	requests, bytes, durSum, durMax int64
	lat                             [latBuckets]int64
}

type minKey struct {
	minute             int64
	grp, method, agent string
	status             int
}

type clientAdd struct {
	agent                           string
	requests, notFound, rej, errors int64
}

type Recorder struct {
	st   *Store
	mu   sync.Mutex
	salt string

	minutes map[minKey]*cell
	paths   map[[3]any]int64 // hour, path, outcome
	clients map[[2]any]*clientAdd
	pathSet map[int64]map[string]bool
	cliSet  map[int64]map[string]bool
	chans   map[[3]any]int64 // hour, source, kind -> page views
	chanV   map[[3]any]bool  // hour, source, client (distinct visitors)
	chanSet map[int64]map[string]bool

	started   time.Time
	lastFlush time.Time
	flushErr  string
}

func newRecorder(st *Store) *Recorder {
	r := &Recorder{st: st, started: time.Now()}
	if _, err := st.db.Exec(trafficSchemaV1); err != nil {
		log.Println("traffic schema:", err)
	}
	r.reset()
	r.salt = r.loadSalt()
	return r
}

func (r *Recorder) reset() {
	r.minutes = map[minKey]*cell{}
	r.paths = map[[3]any]int64{}
	r.clients = map[[2]any]*clientAdd{}
	r.pathSet = map[int64]map[string]bool{}
	r.cliSet = map[int64]map[string]bool{}
	r.chans = map[[3]any]int64{}
	r.chanV = map[[3]any]bool{}
	r.chanSet = map[int64]map[string]bool{}
}

func (r *Recorder) loadSalt() string {
	var v string
	if err := r.st.db.QueryRow(`SELECT v FROM tr_meta WHERE k='salt'`).Scan(&v); err == nil && v != "" {
		return v
	}
	b := make([]byte, 16)
	rand.Read(b)
	v = hex.EncodeToString(b)
	r.st.db.Exec(`INSERT OR REPLACE INTO tr_meta(k,v) VALUES('salt',?)`, v)
	return v
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status, w.wrote = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.status, w.wrote = 200, true
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

var knownMethods = map[string]bool{"GET": true, "POST": true, "HEAD": true, "OPTIONS": true, "PUT": true, "DELETE": true, "PATCH": true}

func (r *Recorder) middleware(s *Server, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/admin") { // the admin view does not count itself
			next.ServeHTTP(w, req)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		func() {
			defer func() {
				if rec := recover(); rec != nil { // count the failure, then let net/http's own recovery behave as before
					sw.status = 500
					r.record(s, req, sw, start)
					panic(rec)
				}
			}()
			next.ServeHTTP(sw, req)
		}()
		r.record(s, req, sw, start)
	})
}

func (r *Recorder) record(s *Server, req *http.Request, sw *statusWriter, start time.Time) {
	now := time.Now()
	ms := int(now.Sub(start) / time.Millisecond)
	method := req.Method
	if !knownMethods[method] {
		method = "OTHER"
	}
	grp := req.Pattern // set by the mux: "GET /v1/stats", "GET /" (static files)...
	switch {
	case grp == "GET /":
		grp = "static site"
	case grp == "":
		grp = "(no route)"
	}
	if len(grp) > 48 {
		grp = grp[:48]
	}
	path := req.URL.Path
	if strings.HasPrefix(path, "/f/") { // a feedback link's token is a bearer secret: never keep it in traffic counts
		path = "/f/{token}"
	}
	if strings.HasPrefix(path, "/v1/receipts/") && path != "/v1/receipts/batch" { // counts must not say whose card was deleted
		path = "/v1/receipts/{id}"
	}
	if len(path) > 200 {
		path = path[:200]
	}
	ua := req.Header.Get("User-Agent")
	agent, kind := classifyAgent(ua)
	source := channelOf(req, sw.status, req.Host)
	bucket := statusBucket(sw.status)
	minute, hour := now.Unix()/60, now.Unix()/3600
	client := r.clientHash(s.ip(req), ua, now)

	r.mu.Lock()
	defer r.mu.Unlock()
	mk := minKey{minute: minute, grp: grp, method: method, status: sw.status, agent: agent}
	c := r.minutes[mk]
	if c == nil {
		c = &cell{}
		r.minutes[mk] = c
	}
	c.requests++
	c.bytes += sw.bytes
	c.durSum += int64(ms)
	if int64(ms) > c.durMax {
		c.durMax = int64(ms)
	}
	c.lat[latBucket(ms)]++

	ps := r.pathSet[hour]
	if ps == nil {
		ps = map[string]bool{}
		r.pathSet[hour] = ps
	}
	if !ps[path] {
		if len(ps) >= pathCapPerHour {
			path = overflowPath
		} else {
			ps[path] = true
		}
	}
	r.paths[[3]any{hour, path, bucket}]++

	cs := r.cliSet[hour]
	if cs == nil {
		cs = map[string]bool{}
		r.cliSet[hour] = cs
	}
	if !cs[client] {
		if len(cs) >= clientCapPerHr {
			client = overflowClient
		} else {
			cs[client] = true
		}
	}
	if source != "" {
		xs := r.chanSet[hour]
		if xs == nil {
			xs = map[string]bool{}
			r.chanSet[hour] = xs
		}
		if !xs[source] {
			if len(xs) >= chanCapPerHour {
				source = "(other)"
			} else {
				xs[source] = true
			}
		}
		r.chans[[3]any{hour, source, kind}]++
		if kind == "browser" { // visitors = browsers only; bots and link previews are counted apart
			r.chanV[[3]any{hour, source, client}] = true
		}
	}
	ca := r.clients[[2]any{hour, client}]
	if ca == nil {
		ca = &clientAdd{agent: agent}
		r.clients[[2]any{hour, client}] = ca
	}
	ca.requests++
	switch bucket {
	case "404":
		ca.notFound++
	case "reject":
		ca.rej++
	case "5xx":
		ca.errors++
	}
}

var refRe = regexp.MustCompile(`[^a-z0-9._-]`)

// cleanRef normalizes a ?ref= tag: lowercase, [a-z0-9._-], at most 32 characters.
func cleanRef(v string) string {
	v = refRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(v)), "")
	if len(v) > 32 {
		v = v[:32]
	}
	return v
}

// channelOf names where a page view came from: an explicit ?ref= tag ("ref:hn"), else the
// external referrer's host only ("via:news.ycombinator.com"). Only successful GETs of pages
// (no assets, no API) count; anything else, and direct visits, return "".
func channelOf(req *http.Request, status int, host string) string {
	if req.Method != http.MethodGet || status < 200 || status >= 300 {
		return ""
	}
	p := req.URL.Path
	if strings.HasPrefix(p, "/v1/") || strings.HasPrefix(p, "/mcp") || strings.HasPrefix(p, "/admin") || p == "/healthz" {
		return ""
	}
	if i := strings.LastIndex(p, "/"); strings.Contains(p[i+1:], ".") && !strings.HasSuffix(p, ".html") {
		return ""
	}
	if v := cleanRef(req.URL.Query().Get("ref")); v != "" {
		return "ref:" + v
	}
	if ru, err := url.Parse(req.Referer()); err == nil && ru.Hostname() != "" {
		h := strings.TrimPrefix(strings.ToLower(ru.Hostname()), "www.")
		if h != strings.TrimPrefix(strings.ToLower(host), "www.") && len(h) <= 64 {
			return "via:" + refRe.ReplaceAllString(h, "")
		}
	}
	return ""
}

func (r *Recorder) clientHash(ip, ua string, now time.Time) string {
	sum := sha256.Sum256([]byte(r.salt + "|" + now.UTC().Format("2006-01-02") + "|" + ip + "|" + ua))
	return hex.EncodeToString(sum[:8])
}

// flush writes the in-memory counts to SQLite in one transaction (adds to existing rows).
func (r *Recorder) flush() {
	r.mu.Lock()
	minutes, paths, clients, chans, chanV := r.minutes, r.paths, r.clients, r.chans, r.chanV
	for h := range r.pathSet { // keep only the current and previous hour's cap sets
		if h < time.Now().Unix()/3600-1 {
			delete(r.pathSet, h)
			delete(r.cliSet, h)
			delete(r.chanSet, h)
		}
	}
	r.minutes = map[minKey]*cell{}
	r.paths = map[[3]any]int64{}
	r.clients = map[[2]any]*clientAdd{}
	r.chans = map[[3]any]int64{}
	r.chanV = map[[3]any]bool{}
	r.mu.Unlock()
	if len(minutes) == 0 && len(paths) == 0 && len(clients) == 0 && len(chans) == 0 {
		return
	}
	err := r.write(minutes, paths, clients, chans, chanV)
	r.mu.Lock()
	r.lastFlush = time.Now()
	r.flushErr = ""
	if err != nil {
		r.flushErr = err.Error()
	}
	r.mu.Unlock()
	if err != nil {
		log.Println("traffic flush:", err)
	}
}

func (r *Recorder) write(minutes map[minKey]*cell, paths map[[3]any]int64, clients map[[2]any]*clientAdd, chans map[[3]any]int64, chanV map[[3]any]bool) error {
	tx, err := r.st.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, c := range minutes {
		args := []any{k.minute, k.grp, k.method, k.status, k.agent, c.requests, c.bytes, c.durSum, c.durMax}
		for _, n := range c.lat {
			args = append(args, n)
		}
		if _, err := tx.Exec(`INSERT INTO tr_minute(minute,grp,method,status,agent,requests,bytes_out,dur_sum,dur_max,l0,l1,l2,l3,l4,l5,l6,l7,l8,l9,l10)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(minute,grp,method,status,agent) DO UPDATE SET requests=requests+excluded.requests, bytes_out=bytes_out+excluded.bytes_out,
			dur_sum=dur_sum+excluded.dur_sum, dur_max=max(dur_max,excluded.dur_max),
			l0=l0+excluded.l0,l1=l1+excluded.l1,l2=l2+excluded.l2,l3=l3+excluded.l3,l4=l4+excluded.l4,l5=l5+excluded.l5,
			l6=l6+excluded.l6,l7=l7+excluded.l7,l8=l8+excluded.l8,l9=l9+excluded.l9,l10=l10+excluded.l10`, args...); err != nil {
			return err
		}
	}
	for k, n := range paths {
		if _, err := tx.Exec(`INSERT INTO tr_path(hour,path,outcome,requests) VALUES(?,?,?,?)
			ON CONFLICT(hour,path,outcome) DO UPDATE SET requests=requests+excluded.requests`, k[0], k[1], k[2], n); err != nil {
			return err
		}
	}
	for k, c := range clients {
		if _, err := tx.Exec(`INSERT INTO tr_client(hour,client,agent,requests,not_found,rejects,errors) VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(hour,client) DO UPDATE SET requests=requests+excluded.requests, not_found=not_found+excluded.not_found,
			rejects=rejects+excluded.rejects, errors=errors+excluded.errors`, k[0], k[1], c.agent, c.requests, c.notFound, c.rej, c.errors); err != nil {
			return err
		}
	}
	for k, n := range chans {
		if _, err := tx.Exec(`INSERT INTO tr_chan(hour,source,kind,requests) VALUES(?,?,?,?)
			ON CONFLICT(hour,source,kind) DO UPDATE SET requests=requests+excluded.requests`, k[0], k[1], k[2], n); err != nil {
			return err
		}
	}
	for k := range chanV {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO tr_chan_v(hour,source,client) VALUES(?,?,?)`, k[0], k[1], k[2]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Recorder) purge(days int) {
	cut := time.Now().Add(-time.Duration(days) * 24 * time.Hour).Unix()
	r.st.db.Exec(`DELETE FROM tr_minute WHERE minute < ?`, cut/60)
	r.st.db.Exec(`DELETE FROM tr_path WHERE hour < ?`, cut/3600)
	r.st.db.Exec(`DELETE FROM tr_client WHERE hour < ?`, cut/3600)
	r.st.db.Exec(`DELETE FROM tr_chan WHERE hour < ?`, cut/3600)
	r.st.db.Exec(`DELETE FROM tr_chan_v WHERE hour < ?`, cut/3600)
	r.st.db.Exec(`DELETE FROM day_count WHERE day < ?`, cut/86400)
	r.st.db.Exec(`DELETE FROM receipt_gone WHERE rcv < ?`, time.Now().Add(-badWindow).Unix()) // no longer affects any limit or mark
}

// run flushes every few seconds and prunes old rows hourly. Call once from main.
func (r *Recorder) run(retentionDays int) {
	flush, prune := time.NewTicker(5*time.Second), time.NewTicker(time.Hour)
	r.purge(retentionDays)
	for {
		select {
		case <-flush.C:
			r.flush()
		case <-prune.C:
			r.purge(retentionDays)
		}
	}
}

var _ = sql.ErrNoRows

// noteMCP counts one MCP call by what it did, not just that POST /mcp returned 200 (a failed tool call is still HTTP 200). The label is
// built only from fixed method names and our own tool names, so it carries nothing a caller typed. It appears in the admin path table as
// "mcp:<method>[:<tool>]" with outcomes 2xx (worked) and reject (the tool returned an error).
func (r *Recorder) noteMCP(label string, ok bool) {
	r.countMCP("mcp:"+label, map[bool]string{true: "2xx", false: "reject"}[ok])
}

// noteMCPReject adds the reason for a rejected tool call, from a fixed list, as "mcp:reject:<tool>:<reason>". It is in addition to the
// plain "reject" count from noteMCP, so the totals still add up (sum of reasons per tool = that tool's reject count).
func (r *Recorder) noteMCPReject(tool, reason string) {
	r.countMCP("mcp:reject:"+tool+":"+reason, "reject")
}

func (r *Recorder) countMCP(path, bucket string) {
	hour := time.Now().Unix() / 3600
	r.mu.Lock()
	defer r.mu.Unlock()
	ps := r.pathSet[hour]
	if ps == nil {
		ps = map[string]bool{}
		r.pathSet[hour] = ps
	}
	if !ps[path] {
		if len(ps) >= pathCapPerHour {
			path = overflowPath
		} else {
			ps[path] = true
		}
	}
	r.paths[[3]any{hour, path, bucket}]++
}
