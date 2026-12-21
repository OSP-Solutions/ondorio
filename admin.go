package main

// Admin traffic view: GET /admin (page), /admin/api/traffic[.csv] (data), guarded by ONDORIO_ADMIN_TOKEN.
// Without a token the whole /admin tree answers 404, so nothing is exposed by default.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const adminCookie = "ondorio_admin"
const adminSession = 12 * time.Hour

func (s *Server) adminOn() bool { return s.cfg.AdminToken != "" }

func (s *Server) sessionValue(exp int64) string {
	m := hmac.New(sha256.New, []byte(s.cfg.AdminToken))
	fmt.Fprintf(m, "ondorio-admin-session|%d", exp)
	return strconv.FormatInt(exp, 10) + "." + hex.EncodeToString(m.Sum(nil))
}

func (s *Server) adminAuthed(r *http.Request) bool {
	if !s.adminOn() {
		return false
	}
	c, err := r.Cookie(adminCookie)
	if err != nil {
		return false
	}
	exp, err := strconv.ParseInt(strings.SplitN(c.Value, ".", 2)[0], 10, 64)
	if err != nil || exp < time.Now().Unix() {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.sessionValue(exp))) == 1
}

func adminHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
}

func (s *Server) adminGate(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		adminHeaders(w)
		if !s.adminOn() {
			http.NotFound(w, r)
			return
		}
		if !s.adminAuthed(r) {
			writeJSON(w, 401, map[string]any{"error": "not signed in"})
			return
		}
		h(w, r)
	}
}

func (s *Server) hAdminLogin(w http.ResponseWriter, r *http.Request) {
	adminHeaders(w)
	if !s.adminOn() {
		http.NotFound(w, r)
		return
	}
	if !s.adminFail.allow(s.ip(r)) {
		writeJSON(w, 429, map[string]any{"error": "too many attempts, wait a minute"})
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if e := decode(r, &body); e != nil {
		writeErr(w, e)
		return
	}
	a, b := sha256.Sum256([]byte(body.Token)), sha256.Sum256([]byte(s.cfg.AdminToken))
	if subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
		writeJSON(w, 401, map[string]any{"error": "wrong token"})
		return
	}
	exp := time.Now().Add(adminSession).Unix()
	http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: s.sessionValue(exp), Path: "/admin", MaxAge: int(adminSession.Seconds()),
		HttpOnly: true, Secure: s.cfg.TrustProxy, SameSite: http.SameSiteStrictMode})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) hAdminLogout(w http.ResponseWriter, r *http.Request) {
	adminHeaders(w)
	http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: "", Path: "/admin", MaxAge: -1, HttpOnly: true, Secure: s.cfg.TrustProxy, SameSite: http.SameSiteStrictMode})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) hAdminPage(w http.ResponseWriter, r *http.Request) {
	adminHeaders(w)
	if !s.adminOn() {
		http.NotFound(w, r)
		return
	}
	nb := make([]byte, 12)
	rand.Read(nb)
	nonce := hex.EncodeToString(nb)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+
		"'; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, strings.ReplaceAll(adminHTML, "{{NONCE}}", nonce))
}

func (s *Server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin", s.hAdminPage)
	mux.HandleFunc("POST /admin/login", s.hAdminLogin)
	mux.HandleFunc("POST /admin/logout", s.hAdminLogout)
	mux.HandleFunc("GET /admin/api/traffic", s.adminGate(s.hTraffic))
	mux.HandleFunc("GET /admin/api/traffic.csv", s.adminGate(s.hTrafficCSV))
	mux.HandleFunc("GET /admin/api/product", s.adminGate(s.hProduct))
}

// ---------------------------------------------------------------- query model

var presets = map[string]int64{"1h": 60, "6h": 360, "24h": 1440, "7d": 10080, "30d": 43200, "90d": 129600}
var steps = []int64{1, 5, 15, 60, 360, 1440}
var stepNames = map[string]int64{"1m": 1, "5m": 5, "15m": 15, "1h": 60, "6h": 360, "1d": 1440}

type window struct{ start, end, step int64 } // epoch minutes, end exclusive

func (s *Server) parseWindow(q url.Values) window {
	now := time.Now().UTC()
	parse := func(v string, end bool) (time.Time, bool) {
		if len(v) == 10 {
			if t, err := time.Parse("2006-01-02", v); err == nil {
				if end {
					t = t.AddDate(0, 0, 1)
				}
				return t, true
			}
		} else if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t, true
		}
		return time.Time{}, false
	}
	from, ok1 := parse(q.Get("from"), false)
	to, ok2 := parse(q.Get("to"), true)
	if !ok1 || !ok2 {
		m, ok := presets[q.Get("range")]
		if !ok {
			m = presets["24h"]
		}
		to, from = now.Add(time.Minute), now.Add(-time.Duration(m-1)*time.Minute)
	}
	w := window{start: from.Unix() / 60, end: to.Unix() / 60}
	if w.end <= w.start {
		w.end = w.start + 1
	}
	if max := int64(s.cfg.TrafficDays)*1440 + 1440; w.end-w.start > max {
		w.start = w.end - max
	}
	span := w.end - w.start
	w.step = stepNames[q.Get("interval")]
	if w.step == 0 {
		w.step = 1440
		for _, st := range steps {
			if span/st <= 240 {
				w.step = st
				break
			}
		}
	}
	for span/w.step > 1500 {
		w.step *= 2
	}
	w.start -= w.start % w.step
	return w
}

func iso(minute int64) string { return time.Unix(minute*60, 0).UTC().Format("2006-01-02T15:04Z") }

func intList(v []int) string {
	p := make([]string, len(v))
	for i, n := range v {
		p[i] = strconv.Itoa(n)
	}
	return strings.Join(p, ",")
}

func quoteList(v []string) string { // only ever fed the fixed agent names above
	p := make([]string, len(v))
	for i, n := range v {
		p[i] = "'" + strings.ReplaceAll(n, "'", "''") + "'"
	}
	return strings.Join(p, ",")
}

var (
	cNF = "status IN (404,410)"
	cRJ = "status IN (" + intList(rejectCodes) + ")"
	cO4 = "(status BETWEEN 400 AND 499 AND status NOT IN (404,410,499," + intList(rejectCodes) + "))"
	cAB = "status IN (0,499)"
)

func statusCond(name string) string {
	if n, err := strconv.Atoi(name); err == nil {
		return "status=" + strconv.Itoa(n)
	}
	switch name {
	case "2xx":
		return "status BETWEEN 200 AND 299"
	case "3xx":
		return "status BETWEEN 300 AND 399"
	case "404":
		return cNF
	case "reject":
		return cRJ
	case "4xx":
		return cO4
	case "5xx":
		return "status >= 500"
	case "aborted":
		return cAB
	case "failed":
		return "(status >= 400 AND status != 499 OR status = 0)"
	}
	return "1=0"
}

type filt struct {
	where string
	args  []any
}

func (s *Server) parseFilter(q url.Values, w window) filt {
	f := filt{where: "minute >= ? AND minute < ?", args: []any{w.start, w.end}}
	if v := q.Get("route"); v != "" {
		f.where += " AND grp = ?"
		f.args = append(f.args, v)
	}
	if v := strings.ToUpper(q.Get("method")); v != "" {
		f.where += " AND method = ?"
		f.args = append(f.args, v)
	}
	if v := q.Get("status"); v != "" {
		f.where += " AND " + statusCond(v)
	}
	if v := q.Get("agent"); v != "" {
		f.where += " AND agent = ?"
		f.args = append(f.args, v)
	}
	switch k := q.Get("audience"); k {
	case "client", "browser", "crawler", "script":
		f.where += " AND agent IN (" + quoteList(agentsOfKind(k)) + ")"
	}
	return f
}

// Metrics is one row of aggregate numbers (a whole range, one interval, or one breakdown key).
type Metrics struct {
	Key         string   `json:"key,omitempty"`
	T           string   `json:"t,omitempty"`
	Requests    int64    `json:"requests"`
	Bytes       int64    `json:"bytes"`
	OK          int64    `json:"ok"`
	Redirect    int64    `json:"redirect"`
	NotFound    int64    `json:"not_found"`
	Rejected    int64    `json:"rejected"`
	Other4xx    int64    `json:"other_4xx"`
	ServerError int64    `json:"server_error"`
	Aborted     int64    `json:"aborted"`
	RateLimited int64    `json:"rate_limited"`
	Client      int64    `json:"agent_clients"`
	Browser     int64    `json:"browsers"`
	Crawler     int64    `json:"crawlers"`
	Script      int64    `json:"scripts"`
	DurMax      int64    `json:"max_ms"`
	AvgMs       *float64 `json:"avg_ms"`
	P50         *float64 `json:"p50_ms"`
	P95         *float64 `json:"p95_ms"`
	P99         *float64 `json:"p99_ms"`
	SuccessPct  *float64 `json:"success_pct"`
	Unique      *int64   `json:"unique_clients,omitempty"`
	Receipts    *int64   `json:"receipts,omitempty"`
	Outcomes    *int64   `json:"outcomes,omitempty"`
	Devices     *int64   `json:"new_devices,omitempty"`
	durSum      int64
	lat         [latBuckets]int64
}

func sumIf(cond string) string {
	return "COALESCE(SUM(CASE WHEN " + cond + " THEN requests ELSE 0 END),0)"
}

func metricSelect() string {
	cols := []string{
		"COALESCE(SUM(requests),0)", "COALESCE(SUM(bytes_out),0)", "COALESCE(SUM(dur_sum),0)", "COALESCE(MAX(dur_max),0)",
		sumIf("status BETWEEN 200 AND 299"), sumIf("status BETWEEN 300 AND 399"), sumIf(cNF), sumIf(cRJ), sumIf(cO4),
		sumIf("status >= 500"), sumIf(cAB), sumIf("status=429"),
		sumIf("agent IN (" + quoteList(agentsOfKind("client")) + ")"), sumIf("agent IN (" + quoteList(agentsOfKind("browser")) + ")"),
		sumIf("agent IN (" + quoteList(agentsOfKind("crawler")) + ")"), sumIf("agent IN (" + quoteList(agentsOfKind("script")) + ")"),
	}
	for i := 0; i < latBuckets; i++ {
		cols = append(cols, "COALESCE(SUM(l"+strconv.Itoa(i)+"),0)")
	}
	return strings.Join(cols, ",")
}

func (m *Metrics) dests() []any {
	d := []any{&m.Requests, &m.Bytes, &m.durSum, &m.DurMax, &m.OK, &m.Redirect, &m.NotFound, &m.Rejected, &m.Other4xx,
		&m.ServerError, &m.Aborted, &m.RateLimited, &m.Client, &m.Browser, &m.Crawler, &m.Script}
	for i := range m.lat {
		d = append(d, &m.lat[i])
	}
	return d
}

func pf(v float64) *float64 { v = math.Round(v*10) / 10; return &v }

func percentile(lat [latBuckets]int64, q float64, top int64) *float64 {
	var total int64
	for _, n := range lat {
		total += n
	}
	if total == 0 {
		return nil
	}
	target, seen := q*float64(total), int64(0)
	for i, n := range lat {
		if n > 0 && float64(seen+n) >= target {
			lo, hi := 0.0, float64(top)
			if i > 0 {
				lo = float64(latEdges[i-1])
			}
			if i < len(latEdges) {
				hi = float64(latEdges[i])
			} else if hi < float64(latEdges[len(latEdges)-1]) {
				hi = float64(latEdges[len(latEdges)-1])
			}
			return pf(math.Min(hi, lo+(hi-lo)*(target-float64(seen))/float64(n)))
		}
		seen += n
	}
	return pf(float64(top))
}

func (m *Metrics) finish() {
	if m.Requests > 0 {
		m.AvgMs = pf(float64(m.durSum) / float64(m.Requests))
		m.SuccessPct = pf(float64(m.OK+m.Redirect) * 100 / float64(m.Requests))
	}
	m.P50, m.P95, m.P99 = percentile(m.lat, .5, m.DurMax), percentile(m.lat, .95, m.DurMax), percentile(m.lat, .99, m.DurMax)
}

func (s *Server) queryMetrics(extra, group, tail string, f filt) ([]Metrics, error) {
	sel := "SELECT "
	if extra != "" {
		sel += extra + ","
	}
	q := sel + metricSelect() + " FROM tr_minute WHERE " + f.where
	if group != "" {
		q += " GROUP BY " + group
	}
	rows, err := s.st.db.Query(q+" "+tail, f.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Metrics
	for rows.Next() {
		var m Metrics
		var key any
		d := m.dests()
		if extra != "" {
			d = append([]any{&key}, d...)
		}
		if err := rows.Scan(d...); err != nil {
			return nil, err
		}
		switch v := key.(type) {
		case int64:
			m.Key = strconv.FormatInt(v, 10)
		case string:
			m.Key = v
		}
		m.finish()
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Server) count(q string, args ...any) int64 {
	var n int64
	s.st.db.QueryRow(q, args...).Scan(&n)
	return n
}

var statusNames = map[string]string{"0": "Client closed / no response", "200": "OK", "201": "Created", "204": "No content", "301": "Moved permanently",
	"302": "Found", "304": "Not modified", "308": "Permanent redirect", "400": "Bad request", "401": "Unauthorized", "403": "Forbidden",
	"404": "Not found", "405": "Method not allowed", "408": "Request timeout", "413": "Payload too large", "429": "Too many requests",
	"499": "Client closed request", "500": "Server error", "502": "Bad gateway", "503": "Unavailable", "504": "Gateway timeout"}

func (s *Server) buildReport(q url.Values) (map[string]any, error) {
	s.rec.flush()
	w := s.parseWindow(q)
	f := s.parseFilter(q, w)
	totals, err := s.queryMetrics("", "", "", f)
	if err != nil {
		return nil, err
	}
	t := totals[0]
	span := float64(w.end-w.start) * 60
	totalOut := map[string]any{"metrics": t, "avg_rps": math.Round(float64(t.Requests)/span*1000) / 1000}
	var peakN int64
	var peakAt int64
	s.st.db.QueryRow(`SELECT minute, SUM(requests) n FROM tr_minute WHERE `+f.where+` GROUP BY minute ORDER BY n DESC LIMIT 1`, f.args...).Scan(&peakAt, &peakN)
	totalOut["peak_per_min"], totalOut["peak_at"] = peakN, ""
	if peakN > 0 {
		totalOut["peak_at"] = iso(peakAt)
	}

	h0, h1 := w.start/60, (w.end+59)/60
	clientWhere, clientArgs := "hour >= ? AND hour < ? AND client != ?", []any{h0, h1, overflowClient}
	if k := q.Get("audience"); k == "client" || k == "browser" || k == "crawler" || k == "script" {
		clientWhere += " AND agent IN (" + quoteList(agentsOfKind(k)) + ")"
	}
	totalOut["unique_clients"] = s.count(`SELECT COUNT(DISTINCT client) FROM tr_client WHERE `+clientWhere, clientArgs...)

	// time series (+ product activity from the app tables)
	bucket := fmt.Sprintf("(minute/%d)*%d", w.step, w.step)
	rows, err := s.queryMetrics(bucket, bucket, "", f)
	if err != nil {
		return nil, err
	}
	byT := map[int64]Metrics{}
	for _, m := range rows {
		n, _ := strconv.ParseInt(m.Key, 10, 64)
		byT[n] = m
	}
	uniq := map[int64]int64{}
	if w.step >= 60 {
		sh := w.step / 60
		ur, err := s.st.db.Query(fmt.Sprintf(`SELECT (hour/%d)*%d, COUNT(DISTINCT client) FROM tr_client WHERE %s GROUP BY 1`, sh, sh, clientWhere), clientArgs...)
		if err == nil {
			for ur.Next() {
				var h, n int64
				ur.Scan(&h, &n)
				uniq[h*60] = n
			}
			ur.Close()
		}
	}
	act := func(table, col string) map[int64]int64 {
		m := map[int64]int64{}
		stepS := w.step * 60
		r, err := s.st.db.Query(fmt.Sprintf(`SELECT (%s/%d)*%d, COUNT(*) FROM %s WHERE %s >= ? AND %s < ? GROUP BY 1`, col, stepS, stepS, table, col, col), w.start*60, w.end*60)
		if err == nil {
			for r.Next() {
				var b, n int64
				r.Scan(&b, &n)
				m[b/60] = n
			}
			r.Close()
		}
		return m
	}
	recs, outs, devs := act("receipt", "ts"), act("outcome", "ts"), act("device", "created")
	var series []Metrics
	var sumRec, sumOut, sumDev int64
	for tm := w.start; tm < w.end; tm += w.step {
		m := byT[tm]
		m.Key, m.T = "", iso(tm)
		if w.step >= 60 {
			u := uniq[tm]
			m.Unique = &u
		}
		a, b, c := recs[tm], outs[tm], devs[tm]
		m.Receipts, m.Outcomes, m.Devices = &a, &b, &c
		sumRec, sumOut, sumDev = sumRec+a, sumOut+b, sumDev+c
		series = append(series, m)
	}
	totalOut["activity"] = map[string]int64{"receipts": sumRec, "outcomes": sumOut, "new_devices": sumDev}

	group := func(col string, limit int) []Metrics {
		r, err := s.queryMetrics(col, col, fmt.Sprintf("ORDER BY SUM(requests) DESC LIMIT %d", limit), f)
		if err != nil {
			return nil
		}
		return r
	}
	statuses := group("status", 40)
	type st struct {
		Metrics
		Name string `json:"name"`
	}
	var statusRows []st
	for _, m := range statuses {
		statusRows = append(statusRows, st{m, statusNames[m.Key]})
	}

	out := map[string]any{
		"window":  map[string]any{"from": iso(w.start), "to": iso(w.end), "interval": fmt.Sprintf("%dm", w.step), "interval_minutes": w.step, "points": len(series)},
		"filters": map[string]string{"route": q.Get("route"), "method": q.Get("method"), "status": q.Get("status"), "audience": q.Get("audience"), "agent": q.Get("agent")},
		"totals":  totalOut, "series": series, "statuses": statusRows,
		"by_route": group("grp", 30), "by_agent": group("agent", 25), "by_method": group("method", 10),
		"mcp":         s.mcpSummary(w, q),
		"answers":     s.answerQuality(w),
		"top_paths":   s.topPaths(w, q, false),
		"error_paths": s.topPaths(w, q, true),
		"top_clients": s.topClients(clientWhere, clientArgs),
		"channels":    s.channels(w),
		"facets":      s.facets(),
		"health":      s.rec.health(s),
		"notes": map[string]string{
			"scope":    "Requests that reached the Ondorio server. Requests Caddy answered itself (502 while Ondorio is down, TLS failures, port scans) are not counted. The admin pages are excluded.",
			"clients":  "Unique clients = daily-rotating salted hash of IP + user agent, counted per hour then de-duplicated; they ignore route/method/status filters.",
			"paths":    "Path tables ignore the route/method/status filters; at most 500 paths and 20,000 clients are kept per hour (the rest are grouped as (other)/(overflow)).",
			"latency":  "Percentiles are estimated from a histogram with buckets up to 5 s.",
			"channels": "Channels count successful page loads (not assets or API calls). A link tagged ?ref=name shows as ref:name; otherwise the referring site's host shows as via:host. Visitors are distinct daily-rotating client hashes. Direct visits are not listed. Tags carry no personal data; the page does not remember the tag after the first load.",
			"rejected": "Rejected = 400, 401, 403, 405, 406, 408, 411, 413, 414, 415, 421, 429, 431, 451. 404/410 are counted separately.",
		},
	}
	return out, nil
}

// channels lists where page views came from: ?ref= tags and referrer hosts (see channelOf).
// "humans" are browser page views; "other" are crawlers, scripts and agent clients (link
// previews and bots often follow shared links, so they are kept apart).
func (s *Server) channels(w window) []map[string]any {
	h0, h1 := w.start/60, (w.end+59)/60
	out := []map[string]any{}
	rows, err := s.st.db.Query(`SELECT source, SUM(CASE WHEN kind='browser' THEN requests ELSE 0 END), SUM(CASE WHEN kind!='browser' THEN requests ELSE 0 END)
		FROM tr_chan WHERE hour >= ? AND hour < ? GROUP BY source ORDER BY 2 DESC, 3 DESC LIMIT 50`, h0, h1)
	if err != nil {
		return out
	}
	type row struct {
		src          string
		human, other int64
	}
	var all []row
	for rows.Next() {
		var r row
		rows.Scan(&r.src, &r.human, &r.other)
		all = append(all, r)
	}
	rows.Close()
	for _, r := range all {
		v := s.count(`SELECT COUNT(DISTINCT client) FROM tr_chan_v WHERE hour >= ? AND hour < ? AND source = ?`, h0, h1, r.src)
		out = append(out, map[string]any{"source": r.src, "page_views": r.human, "other_views": r.other, "visitors": v})
	}
	return out
}

// mcpSummary folds the "mcp:*" pseudo-paths into one table of what agents do over MCP: each method or tool with its ok and rejected
// counts, and for rejected tool calls the reason split (fixed reason names, never caller text).
func (s *Server) mcpSummary(w window, q url.Values) []map[string]any {
	out := []map[string]any{}
	if q.Get("audience") != "" || q.Get("agent") != "" {
		return out
	}
	h0, h1 := w.start/60, (w.end+59)/60
	rs, err := s.st.db.Query(`SELECT path, outcome, SUM(requests) FROM tr_path WHERE hour >= ? AND hour < ? AND path LIKE 'mcp:%' GROUP BY path, outcome`, h0, h1)
	if err != nil {
		return out
	}
	defer rs.Close()
	rows := map[string]map[string]any{}
	order := []string{}
	get := func(k string) map[string]any {
		if rows[k] == nil {
			rows[k] = map[string]any{"name": k, "ok": int64(0), "reject": int64(0), "reasons": map[string]int64{}}
			order = append(order, k)
		}
		return rows[k]
	}
	type reason struct {
		tool, why string
		n         int64
	}
	var reasons []reason
	for rs.Next() {
		var path, outc string
		var n int64
		if rs.Scan(&path, &outc, &n) != nil {
			continue
		}
		rest := strings.TrimPrefix(path, "mcp:")
		if strings.HasPrefix(rest, "answer:") { // preflight answer quality has its own table
			continue
		}
		if strings.HasPrefix(rest, "reject:") {
			if p := strings.SplitN(strings.TrimPrefix(rest, "reject:"), ":", 2); len(p) == 2 {
				reasons = append(reasons, reason{p[0], p[1], n})
			}
			continue
		}
		r := get(strings.TrimPrefix(rest, "tools/call:"))
		if outc == "2xx" {
			r["ok"] = r["ok"].(int64) + n
		} else {
			r["reject"] = r["reject"].(int64) + n
		}
	}
	for _, r := range reasons {
		get(r.tool)["reasons"].(map[string]int64)[r.why] += r.n
	}
	for _, k := range order {
		out = append(out, rows[k])
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ta, tb := a["ok"].(int64)+a["reject"].(int64), b["ok"].(int64)+b["reject"].(int64)
		if ta != tb {
			return ta > tb
		}
		return a["name"].(string) < b["name"].(string)
	})
	return out
}

func (s *Server) topPaths(w window, q url.Values, errorsOnly bool) []map[string]any {
	if q.Get("audience") != "" || q.Get("agent") != "" {
		return []map[string]any{}
	}
	h0, h1 := w.start/60, (w.end+59)/60
	extra := ""
	if errorsOnly {
		extra = " AND outcome IN ('404','reject','4xx','5xx','aborted')"
	}
	rows, err := s.st.db.Query(`SELECT path FROM tr_path WHERE hour >= ? AND hour < ?`+extra+` GROUP BY path ORDER BY SUM(requests) DESC LIMIT 25`, h0, h1)
	if err != nil {
		return nil
	}
	var paths []string
	for rows.Next() {
		var p string
		rows.Scan(&p)
		paths = append(paths, p)
	}
	rows.Close()
	out := []map[string]any{}
	for _, p := range paths {
		row := map[string]any{"path": p}
		var total int64
		r2, err := s.st.db.Query(`SELECT outcome, SUM(requests) FROM tr_path WHERE hour >= ? AND hour < ? AND path = ? GROUP BY outcome`, h0, h1, p)
		if err != nil {
			continue
		}
		for r2.Next() {
			var o string
			var n int64
			r2.Scan(&o, &n)
			row[o] = n
			total += n
		}
		r2.Close()
		row["requests"] = total
		out = append(out, row)
	}
	return out
}

func (s *Server) topClients(where string, args []any) []map[string]any {
	rows, err := s.st.db.Query(`SELECT client, agent, SUM(requests) n, SUM(not_found), SUM(rejects), SUM(errors) FROM tr_client WHERE `+where+
		` GROUP BY client, agent ORDER BY n DESC LIMIT 20`, args...)
	out := []map[string]any{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var c, a string
		var n, nf, rj, er int64
		rows.Scan(&c, &a, &n, &nf, &rj, &er)
		out = append(out, map[string]any{"client": c, "agent": a, "requests": n, "not_found": nf, "rejected": rj, "server_error": er})
	}
	return out
}

func (s *Server) facets() map[string][]string {
	col := func(c string) []string {
		rows, err := s.st.db.Query(`SELECT ` + c + ` FROM tr_minute GROUP BY ` + c + ` ORDER BY SUM(requests) DESC LIMIT 50`)
		out := []string{}
		if err != nil {
			return out
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			rows.Scan(&v)
			out = append(out, v)
		}
		return out
	}
	return map[string][]string{"routes": col("grp"), "methods": col("method"), "agents": col("agent")}
}

func (r *Recorder) health(s *Server) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var first, last int64
	s.st.db.QueryRow(`SELECT COALESCE(MIN(minute),0), COALESCE(MAX(minute),0) FROM tr_minute`).Scan(&first, &last)
	h := map[string]any{"recording_since": r.started.UTC().Format(time.RFC3339), "retention_days": s.cfg.TrafficDays, "flush_error": r.flushErr,
		"rows": s.count(`SELECT COUNT(*) FROM tr_minute`), "pending_in_memory": len(r.minutes)}
	if first > 0 {
		h["first_data"], h["last_data"] = iso(first), iso(last)
	}
	return h
}

func (s *Server) hTraffic(w http.ResponseWriter, r *http.Request) {
	rep, err := s.buildReport(r.URL.Query())
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": "report failed"})
		return
	}
	writeJSON(w, 200, rep)
}

func (s *Server) hTrafficCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.rec.flush()
	win := s.parseWindow(q)
	f := s.parseFilter(q, win)
	bucket := fmt.Sprintf("(minute/%d)*%d", win.step, win.step)
	rows, err := s.queryMetrics(bucket, bucket, "ORDER BY 1", f)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": "export failed"})
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=ondorio-traffic.csv")
	cw := csv.NewWriter(w)
	cw.Write([]string{"interval_start_utc", "requests", "ok_2xx", "redirect_3xx", "not_found", "rejected", "other_4xx", "server_error_5xx", "aborted",
		"rate_limited_429", "agent_clients", "browsers", "crawlers", "scripts", "bytes", "avg_ms", "p95_ms", "max_ms"})
	val := func(p *float64) string {
		if p == nil {
			return ""
		}
		return strconv.FormatFloat(*p, 'f', 1, 64)
	}
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	for _, m := range rows {
		t, _ := strconv.ParseInt(m.Key, 10, 64)
		cw.Write([]string{iso(t), n(m.Requests), n(m.OK), n(m.Redirect), n(m.NotFound), n(m.Rejected), n(m.Other4xx), n(m.ServerError), n(m.Aborted),
			n(m.RateLimited), n(m.Client), n(m.Browser), n(m.Crawler), n(m.Script), n(m.Bytes), val(m.AvgMs), val(m.P95), n(m.DurMax)})
	}
	cw.Flush()
}
