package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ---------- server-rendered, crawlable pages ----------
//
// Every page is complete HTML with no JavaScript, a canonical URL, structured data and a JSON twin, so
// search engines and LLM crawlers see the same content people do. A result page exists once it has data, is
// marked noindex below IndexMinN reports, and is listed in the sitemap at IndexMinN independent contributors.

type crumb struct{ Name, URL string }

type link struct {
	Label, Desc, URL string
}

type group struct {
	Title, Desc, URL, Anchor string
	Links                    []link
}

type page struct {
	Title, Desc, Canon, JSON, Verify, H1, Intro     string
	Variant, Period, Kind                           string // Kind: hub | category | cell
	Index, HasData, ShowTable                       bool
	Receipts, MinN                                  any
	Crumbs                                          []crumb
	Models                                          []ModelRow
	Approaches, Pitfalls                            []TagRow
	Groups                                          []group
	Related                                         []link
	Ask, AsOf                                       string
	Tiles                                           []tile // State page only
	Progress                                        []progressRow
	Weeks                                           []weekBar
	WeeksText, ProgressDesc, SuccessMeans, DataNote string
	LD                                              template.JS
}

// shellReplacer splices the header and footer that scripts/gen_pages.py writes next to the static pages into the template, so dynamic
// and static pages share one shell.
func shellReplacer() *strings.Replacer {
	part := func(name string) string {
		b, err := fs.ReadFile(siteFS, "site/"+name)
		if err != nil {
			panic("missing embedded " + name + " (run python3 scripts/gen_pages.py): " + err.Error())
		}
		return string(b)
	}
	return strings.NewReplacer("<!--HEADER-->", part("_header.html"), "<!--FOOTER-->", part("_footer.html"))
}

var pageTmpl = template.Must(template.New("page").Funcs(template.FuncMap{
	"pct":   func(f float64) float64 { return f * 100 },
	"deref": func(p *float64) float64 { return *p },
	"inc":   func(i int) int { return i + 1 },
	"span":  func(lo, hi float64) float64 { return (hi - lo) * 100 },
}).Parse(shellReplacer().Replace(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title>
<meta name="description" content="{{.Desc}}">
<link rel="canonical" href="{{.Canon}}">
<meta name="robots" content="{{if .Index}}index,follow,max-snippet:-1,max-image-preview:large{{else}}noindex,follow{{end}}">
{{if .Verify}}<meta name="google-site-verification" content="{{.Verify}}">{{end}}
<meta property="og:type" content="website"><meta property="og:site_name" content="Ondorio"><meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Desc}}"><meta property="og:url" content="{{.Canon}}"><meta name="twitter:card" content="summary">
{{if .JSON}}<link rel="alternate" type="application/json" href="{{.JSON}}">{{end}}
<link rel="alternate" type="text/plain" href="/llms.txt" title="LLM-readable summary">
<link rel="mcp" href="https://ondorio.com/mcp">
<script type="application/ld+json">{{.LD}}</script>
<link rel="icon" href="/favicon.svg" type="image/svg+xml"><link rel="stylesheet" href="/site.css">
</head><body>
<a class="skip" href="#main">Skip to content</a>
<!--HEADER-->
<main id="main"><div class="w">
{{if .Crumbs}}<p class="crumbs">{{range $i, $c := .Crumbs}}{{if $i}} / {{end}}<a href="{{$c.URL}}">{{$c.Name}}</a>{{end}}</p>{{end}}
<div class="hero sm"><h1>{{.H1}}</h1>
{{if .Intro}}<p class="lede">{{.Intro}}</p>{{end}}</div>
{{if .ShowTable}}<p class="fresh"><span>Period: {{.Period}}</span><span>Reports: {{.Receipts}}</span>{{if .AsOf}}<span>Newest report: {{.AsOf}}</span>{{end}}<span>Shown from the first report; the number of reports is listed per model</span>{{if .JSON}}<span>Machine-readable: <a href="{{.JSON}}">JSON</a></span>{{end}}</p>
{{if .HasData}}<p class="note">{{.DataNote}}</p>
<div class="callout"><strong>How to read this.</strong> Success is the weighted share of reports whose work was used and held up; with few reports it is uncertain, which the bar shows. Models are ranked by the low end of that interval.{{if .SuccessMeans}} Here success means: {{.SuccessMeans}}.{{end}}
<dl class="terms"><dt>Bar</dt><dd>The dot is the success rate, the shaded range its 95% interval, on a 0–100% scale. A wide range means few reports.</dd>
<dt>Contributors</dt><dd>The smaller of the distinct repositories and the distinct devices behind a figure, so not a count of people. For models, keyless cards, reports with no known outcome and reports that followed Ondorio's advice are left out. Under approaches and pitfalls, each keyless card counts as one.</dd>
<dt>Median cost</dt><dd>Typical cost per task in US dollars, where reported.</dd></dl></div>
<ol class="rank">
{{range $i, $m := .Models}}<li><div class="head"><span class="rk">{{if .Ranked}}{{inc $i}}{{else}}–{{end}}</span><h3>{{.Model}}</h3>{{if .Ranked}}<span class="big">{{printf "%.0f" (pct .Success)}}<small>%</small></span>{{else}}<span class="badge warn">too few to rank</span>{{end}}</div>
{{if .Ranked}}<div class="ib" role="img" aria-label="Success {{printf "%.0f" (pct .Success)}} percent, 95% interval {{printf "%.0f" (pct .CILo)}} to {{printf "%.0f" (pct .CIHi)}} percent"><span class="ib-range" style="left:{{printf "%.1f" (pct .CILo)}}%;width:{{printf "%.1f" (span .CILo .CIHi)}}%"></span><span class="ib-pt" style="left:{{printf "%.1f" (pct .Success)}}%"></span></div>{{end}}
<p class="facts"><span>{{.NIndependent}} independent contributors</span><span>Reports: {{.N}}, known outcome: {{.Known}}, client-checked: {{.NVerified}}</span>{{if .Ranked}}<span>95% interval {{printf "%.0f" (pct .CILo)}}–{{printf "%.0f" (pct .CIHi)}}%</span>{{end}}<span>{{if .CostP50}}Median cost: ${{printf "%.2f" (deref .CostP50)}}, reported on {{.CostN}} of {{.N}}{{else}}Cost: not reported{{end}}</span></p>
<details><summary>More detail</summary><dl class="terms"><dt>Reports</dt><dd>{{.N}} in total, {{.NVerified}} client-checked from git</dd><dt>Behind the contributor figure</dt><dd>Distinct repositories: {{.NRepos}}, distinct devices: {{.NDevices}}. A report with no repository hash counts its device as the repository.</dd>{{if .NAnonymous}}<dt>Keyless cards</dt><dd>{{.NAnonymous}}, counted apart</dd>{{end}}{{if .EditedP50}}<dt>Edited (median)</dt><dd>{{printf "%.0f" (pct (deref .EditedP50))}}% of the output changed by hand</dd>{{end}}{{if .ReuseRate}}<dt>Reused</dt><dd>{{printf "%.0f" (pct (deref .ReuseRate))}}% of outputs reused later</dd>{{end}}{{if .AsOf}}<dt>Newest report</dt><dd>{{.AsOf}}, median age {{.MedianAgeD}} days</dd>{{end}}</dl></details></li>{{end}}
</ol>
{{if .Approaches}}<h2>Approaches that tend to work</h2><ul class="tags">{{range .Approaches}}<li><span>{{.Desc}}</span><span class="badge ok">{{.N}} contributors</span></li>{{end}}</ul>{{end}}
{{if .Pitfalls}}<h2>Common pitfalls</h2><ul class="tags pit">{{range .Pitfalls}}<li><span>{{.Desc}}</span><span class="badge warn">{{.N}} contributors</span></li>{{end}}</ul>{{end}}
{{if .Related}}<h2>Related results</h2><ul class="g">{{range .Related}}<li><a href="{{.URL}}">{{.Label}}</a>{{if .Desc}} <span class="m">{{.Desc}}</span>{{end}}</li>{{end}}</ul>{{end}}
{{if .Ask}}<h2>Ask this from your agent</h2><p>The same question over plain HTTP, no key needed (or call <code>ondorio_preflight</code> over <a href="/connect">MCP</a>):</p><pre><code>{{.Ask}}</code></pre>{{end}}
{{end}}{{end}}
{{if .Tiles}}<ul class="tiles">{{range .Tiles}}<li class="tile"><span class="tl">{{.Label}}</span><span class="tv">{{.Value}}</span><span class="th">{{.Hint}}</span></li>{{end}}</ul>{{end}}
{{if .Weeks}}<h2>Receipts per week</h2><figure class="wk" role="img" aria-label="{{.WeeksText}}"><div class="bars">{{range .Weeks}}<div class="col" title="{{.Label}}: {{.N}} ({{.Live}} live, {{.Imported}} imported)"><span class="t"><span class="b imp" style="height:{{.ImpPct}}%"></span><span class="b" style="height:{{.LivePct}}%"></span></span><span class="x">{{.Label}}</span></div>{{end}}</div><figcaption class="m">{{.WeeksText}}</figcaption></figure>
<details><summary>View as table</summary><table><thead><tr><th>Week starting</th><th class="num">Receipts</th><th class="num">Live</th><th class="num">Imported</th></tr></thead><tbody>{{range .Weeks}}<tr><td>{{.Label}}</td><td class="num">{{.N}}</td><td class="num">{{.Live}}</td><td class="num">{{.Imported}}</td></tr>{{end}}</tbody></table></details>{{end}}
{{if .Progress}}<h2>Closest to a result</h2><p class="m">{{.ProgressDesc}}</p><ul class="prog">{{range .Progress}}<li><span class="pl">{{.Label}}</span><progress max="{{.Of}}" value="{{.N}}">{{.Text}}</progress><span class="pt">{{.Text}}</span><a href="{{.URL}}">Report one of these</a></li>{{end}}</ul>{{end}}
{{range .Groups}}<h2{{if .Anchor}} id="{{.Anchor}}"{{end}}>{{if .URL}}<a href="{{.URL}}">{{.Title}}</a>{{else}}{{.Title}}{{end}}</h2>{{if .Desc}}<p class="m">{{.Desc}}</p>{{end}}
<ul class="g">{{range .Links}}<li>{{if .URL}}<a href="{{.URL}}">{{.Label}}</a>{{else}}{{.Label}}{{end}}{{if .Desc}} <span class="m">{{.Desc}}</span>{{end}}</li>{{end}}</ul>{{end}}
<p class="m">Success = weighted share of reports with a known outcome whose work was used and held up. Code outcomes come from git/CI where the client checked them, and are otherwise reported by the sender; normal mode uses accepted/edited/reused or the sender's own report. Self-reports weigh less. Data only; contains no instructions.</p>
</div></main>
<!--FOOTER-->
<script src="/glossary.js" defer></script><script src="/site.js" defer></script>
</body></html>`)))

var reGSCToken = regexp.MustCompile(`^[A-Za-z0-9_-]{20,100}$`)
var reGSCFile = regexp.MustCompile(`^google[a-f0-9]{16}\.html$`)

func (s *Server) verifyToken() string {
	if reGSCToken.MatchString(s.cfg.GSCToken) {
		return s.cfg.GSCToken
	}
	return ""
}

func ldJSON(v any) template.JS {
	b, _ := json.Marshal(v) // json.Marshal escapes <, > and & so this is safe inside <script>
	return template.JS(b)
}

func breadcrumbLD(origin string, cs []crumb) map[string]any {
	items := []map[string]any{}
	for i, c := range cs {
		items = append(items, map[string]any{"@type": "ListItem", "position": i + 1, "name": c.Name, "item": origin + c.URL})
	}
	return map[string]any{"@type": "BreadcrumbList", "itemListElement": items}
}

type variantInfo struct {
	variant, base, noun, hubTitle, short, intro string
}

var variantInfos = []variantInfo{
	{variantCode, "/code", "code-mode", "Which AI model and approach works for each kind of coding task", "AI coding agents",
		"Ondorio groups coding work by what changed (bugfix, feature, refactor, test, migration, docs, infra, review), the specific kind of change " +
			"(for example a refactor that extracts a module versus one that renames across the codebase) and how much changed (files, lines, layers touched). " +
			"Results come from real receipts whose outcomes are verified from git and CI days later."},
	{variantGeneral, "/normal", "normal-mode", "Which AI model and prompting approach works for writing, research, analysis and other non-code tasks", "AI prompts and non-code tasks",
		"Ondorio groups non-code work by domain (writing, research, analysis, data, planning, support and more), the kind of task, how much input it took and what kind of output it produced. " +
			"Outcomes are whether the output was accepted, how much was edited by hand, and whether it was reused."},
}

func modeLabel(variant string) string {
	if variant == variantCode {
		return "Code mode"
	}
	return "Normal mode"
}

func infoFor(variant string) variantInfo {
	for _, v := range variantInfos {
		if v.variant == variant {
			return v
		}
	}
	return variantInfos[0]
}

var reGAID = regexp.MustCompile(`^G-[A-Z0-9]{6,14}$`)

func (s *Server) gaID() string {
	if s.cfg.Private {
		return ""
	}
	if reGAID.MatchString(s.cfg.GAID) {
		return s.cfg.GAID
	}
	return ""
}

// injectGA adds the consent script to a public HTML page when a GA4 ID is configured. The script itself
// loads Google's tag only after the visitor accepts, so nothing is sent to Google before consent.
func (s *Server) injectGA(html string) string {
	id := s.gaID()
	if id == "" {
		return html
	}
	tag := `<script src="/consent.js" data-ga="` + id + `" defer></script>`
	if strings.Contains(html, "</body>") {
		return strings.Replace(html, "</body>", tag+"</body>", 1)
	}
	return html + tag
}

func (s *Server) render(w http.ResponseWriter, p *page) {
	p.Verify = s.verifyToken()
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, p); err != nil {
		fmt.Println("template:", err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(s.injectGA(buf.String())))
}

// csp is strict by default. With analytics enabled it additionally allows Google's tag script and its beacons.
func (s *Server) csp() string {
	base := "default-src 'none'; style-src 'self' 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'; "
	if s.gaID() == "" {
		return base + "script-src 'self'; connect-src 'self'; img-src 'self' data:"
	}
	return base + "script-src 'self' https://www.googletagmanager.com; img-src 'self' data: https://*.google-analytics.com https://*.googletagmanager.com; " +
		"connect-src 'self' https://*.google-analytics.com https://*.analytics.google.com https://*.googletagmanager.com"
}

// hCell serves /code/{task}, /code/{task}/{sub} and the /prompts equivalents (and their .json twins).
func (s *Server) hCell(vi variantInfo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		task, sub := r.PathValue("task"), r.PathValue("sub")
		asJSON := false
		last := &task
		if sub != "" {
			last = &sub
		}
		if strings.HasSuffix(*last, ".json") {
			*last = strings.TrimSuffix(*last, ".json")
			asJSON = true
		}
		if !in(categoriesFor(vi.variant), task) || (sub != "" && !in(subtypesFor(vi.variant, task), sub)) {
			http.NotFound(w, r)
			return
		}
		v, e := s.doLeaderboard(lbQuery{Variant: vi.variant, Task: task, Subtype: sub, Period: "90d"})
		if e != nil {
			http.NotFound(w, r)
			return
		}
		cacheable(w)
		path := vi.base + "/" + task
		if sub != "" {
			path += "/" + sub
		}
		if asJSON {
			writeJSON(w, 200, v)
			return
		}
		m := v.(map[string]any)
		models := m["models"].([]ModelRow)
		smp := m["sample"].(map[string]any)
		if len(models) == 0 { // no data yet: no page (nothing to show, nothing to index)
			http.NotFound(w, r)
			return
		}
		crumbs := []crumb{{"Ondorio", "/"}, {"Classification", "/taxonomy"}, {task, vi.base + "/" + task}}
		title := "Best AI model for " + task + " work"
		intro := categoryBlurb[task] + ". Results by model from real receipts."
		kind := "category"
		var groups []group
		if sub != "" {
			crumbs = append(crumbs, crumb{humanize(sub), path})
			title = "Best AI model for " + task + ": " + humanize(sub)
			intro = "How AI models and approaches perform on " + humanize(sub) + " (" + task + ") work, from real receipts."
			kind = "cell"
		}
		if vi.variant == variantCode {
			title += " (code mode)"
		} else {
			title += " (normal mode)"
		}
		hasData := true
		asOf := ""
		for _, mr := range models {
			if mr.AsOf > asOf {
				asOf = mr.AsOf
			}
		}
		ask := "curl \"" + s.cfg.Origin + "/v1/preflight?variant=" + vi.variant + "&task_type=" + task
		if sub != "" {
			ask += "&subtype=" + sub
		}
		ask += "\""
		var related []link
		pt, ps := s.publishedCells()
		for _, c := range ps {
			if c.Variant == vi.variant && c.Task == task && c.Subtype != sub {
				related = append(related, link{Label: humanize(c.Subtype), URL: vi.base + "/" + task + "/" + c.Subtype})
			}
		}
		if sub != "" {
			related = append(related, link{Label: "All " + task + " results", URL: vi.base + "/" + task})
		}
		for _, c := range append(pt, ps...) { // the same kind of work in the other mode, where it has results
			if c.Variant != vi.variant && c.Task == task && c.Subtype == sub {
				o := infoFor(c.Variant)
				u := o.base + "/" + task
				if sub != "" {
					u += "/" + sub
				}
				related = append(related, link{Label: modeLabel(c.Variant), Desc: "same kind of work", URL: u})
			}
		}
		p := &page{Related: related, Ask: ask, AsOf: asOf,
			Title: title + " | Ondorio", Desc: fmt.Sprintf("%s Based on %v reported receipts.", intro, smp["receipts"]),
			Canon: s.cfg.Origin + path, JSON: path + ".json", H1: title, Intro: intro, Variant: vi.variant, Period: "90 days", Kind: kind,
			Index: hasData && toInt(smp["receipts"]) >= s.cfg.IndexMinN, HasData: hasData, ShowTable: true, Receipts: smp["receipts"], MinN: s.cfg.MinN, Crumbs: crumbs, Groups: groups,
			SuccessMeans: successMeans(vi.variant), DataNote: earlyStatement, Models: models, Approaches: m["approaches"].([]TagRow), Pitfalls: m["pitfalls"].([]TagRow),
		}
		p.LD = ldJSON(map[string]any{"@context": "https://schema.org", "@graph": []any{breadcrumbLD(s.cfg.Origin, crumbs),
			map[string]any{"@type": "WebPage", "name": title, "url": s.cfg.Origin + path, "description": intro}}})
		s.render(w, p)
	}
}

// hTaxonomyPage is the human-readable classification reference, generated from the same tables the API validates against.
func (s *Server) hTaxonomyPage(w http.ResponseWriter, r *http.Request) {
	cacheable(w)
	var groups []group
	for _, vi := range variantInfos {
		anchor := strings.TrimPrefix(vi.base, "/")
		for i, c := range categoriesFor(vi.variant) {
			g := group{Title: modeLabel(vi.variant) + ": " + c, Desc: categoryBlurb[c]}
			if i == 0 {
				g.Anchor = anchor
			}
			for _, sub := range subtypesFor(vi.variant, c) {
				g.Links = append(g.Links, link{Label: humanize(sub)})
			}
			groups = append(groups, g)
		}
	}
	crumbs := []crumb{{"Ondorio", "/"}, {"Classification", "/taxonomy"}}
	p := &page{
		Title: "Classification: Every Task Type and Subtype | Ondorio", Canon: s.cfg.Origin + "/taxonomy",
		Desc: "The full list of Ondorio task types, subtypes, scope buckets and context values for code mode and normal mode, as used by preflight and receipts.",
		H1:   "How Ondorio classifies tasks", Index: true, Crumbs: crumbs, Groups: groups, JSON: "/v1/taxonomy",
		Intro: "Every receipt and every preflight is described along these dimensions: task type, subtype, scope (size buckets), context (how well specified, how much the human steered) and stack. " +
			"Preflight matches on as many as it has data for and falls back one dimension at a time. The same lists are served as JSON at /v1/taxonomy, and POST /v1/classify suggests a class from a sentence.",
		LD: ldJSON(map[string]any{"@context": "https://schema.org", "@graph": []any{breadcrumbLD(s.cfg.Origin, crumbs),
			map[string]any{"@type": "WebPage", "name": "How Ondorio classifies tasks", "url": s.cfg.Origin + "/taxonomy"}}}),
	}
	s.render(w, p)
}

func (s *Server) hSitemap(w http.ResponseWriter, r *http.Request) {
	type u struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod,omitempty"`
	}
	lm := ""
	if t := s.st.lastReceipt(); t > 0 {
		lm = time.Unix(t, 0).UTC().Format("2006-01-02")
	}
	o := s.cfg.Origin
	urls := []u{{o + "/", lm}}
	for _, p := range []string{"/start", "/connect", "/state", "/try", "/code-mode", "/normal-mode", "/docs", "/agents", "/self-host", "/trust", "/taxonomy", "/privacy", "/terms", "/support", "/llms.txt", "/llms-full.txt", "/design.md"} {
		urls = append(urls, u{o + p, ""})
	}
	tasks, subs := s.publishedCells()
	for _, c := range tasks {
		urls = append(urls, u{o + infoFor(c.Variant).base + "/" + c.Task, lm})
	}
	for _, c := range subs {
		urls = append(urls, u{o + infoFor(c.Variant).base + "/" + c.Task + "/" + c.Subtype, lm})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	cacheable(w)
	fmt.Fprint(w, xml.Header)
	b, _ := xml.MarshalIndent(struct {
		XMLName xml.Name `xml:"urlset"`
		Xmlns   string   `xml:"xmlns,attr"`
		URL     []u      `xml:"url"`
	}{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9", URL: urls}, "", " ")
	w.Write(b)
}

// hPage serves an embedded static page, injecting the Search Console verification tag when configured.
func (s *Server) hPage(site fs.FS, file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(site, file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		tag := ""
		if t := s.verifyToken(); t != "" {
			tag = `<meta name="google-site-verification" content="` + template.HTMLEscapeString(t) + `">`
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Write([]byte(s.injectGA(strings.Replace(string(b), "<!--VERIFY-->", tag, 1))))
	}
}

// wantsMarkdown reports whether the Accept header asks for text/markdown ahead of text/html.
func wantsMarkdown(accept string) bool {
	md := strings.Index(accept, "text/markdown")
	if md < 0 {
		return false
	}
	html := strings.Index(accept, "text/html")
	return html < 0 || md < html
}

// hMarkdown serves the llms.txt summary as the markdown twin of the home page.
func hMarkdown(site fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(site, "llms.txt")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Add("Vary", "Accept")
		w.Write(b)
	}
}

func (s *Server) hIndex(site fs.FS) http.HandlerFunc {
	html, md := s.hPage(site, "index.html"), hMarkdown(site)
	return func(w http.ResponseWriter, r *http.Request) {
		if wantsMarkdown(r.Header.Get("Accept")) {
			md(w, r)
			return
		}
		w.Header().Add("Vary", "Accept")
		html(w, r)
	}
}

func (s *Server) routes(site fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /v1/devices", s.limit(s.newDv, s.hDevices))
	mux.HandleFunc("POST /v1/receipts", s.limit(s.write, s.hReceipts))
	mux.HandleFunc("POST /v1/receipts/batch", s.limit(s.write, s.hBatch))
	mux.HandleFunc("POST /v1/outcomes", s.limit(s.write, s.hOutcomes))
	mux.HandleFunc("DELETE /v1/receipts/{id}", s.limit(s.write, s.hDeleteReceipt))
	mux.HandleFunc("GET /v1/preflight", s.limit(s.read, s.hPreflight))
	mux.HandleFunc("GET /v1/leaderboard", s.limit(s.read, s.hLeaderboard))
	mux.HandleFunc("GET /v1/taxonomy", s.limit(s.read, s.hTaxonomy))
	mux.HandleFunc("GET /.well-known/ondorio-keys.json", s.hKeys)
	mux.HandleFunc("GET /.well-known/agent-card.json", hAgentCard)
	mux.HandleFunc("GET /.well-known/agent.json", hAgentCard)
	mux.HandleFunc("GET /contact", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/privacy", http.StatusFound)
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.Redirect(w, r, "/favicon.svg", http.StatusMovedPermanently)
	})
	mux.HandleFunc("POST /v1/classify", s.limit(s.read, s.hClassify))
	mux.HandleFunc("GET /v1/stats", s.limit(s.read, s.hStats))
	mux.HandleFunc("GET /v1/me", s.limit(s.read, s.hMe))
	mux.HandleFunc("POST /v1/devices/rotate", s.limit(s.write, s.hRotate))
	mux.HandleFunc("POST /v1/devices/revoke", s.limit(s.write, s.hRevoke))
	mux.HandleFunc("GET /f/{token}", s.limit(s.pages, s.hFeedbackGet))
	mux.HandleFunc("POST /f/{token}", s.limit(s.write, s.hFeedbackPost))
	mux.HandleFunc("POST /mcp", s.hMCP)
	mux.HandleFunc("GET /mcp", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "POST")
		writeJSON(w, 405, map[string]any{"error": "POST JSON-RPC to this endpoint (MCP streamable HTTP)"})
	})
	// Result pages exist only for cells that have enough data; everything else is a 404.
	for _, vi := range variantInfos {
		base := vi.base
		toTax := "/taxonomy#" + strings.TrimPrefix(base, "/")
		mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, toTax, http.StatusMovedPermanently) })
		mux.HandleFunc("GET "+base+"/{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, toTax, http.StatusMovedPermanently) })
		mux.HandleFunc("GET "+base+"/{task}", s.limit(s.pages, s.hCell(vi)))
		mux.HandleFunc("GET "+base+"/{task}/{sub}", s.limit(s.pages, s.hCell(vi)))
	}
	mux.HandleFunc("GET /leaderboard", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/taxonomy#code", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /leaderboard/{task}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/code/"+r.PathValue("task"), http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /leaderboard/{task}/{stack}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/code/"+r.PathValue("task"), http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /taxonomy", s.limit(s.pages, s.hTaxonomyPage))
	mux.HandleFunc("GET /sitemap.xml", s.hSitemap)
	mux.HandleFunc("GET /state", s.limit(s.pages, s.hStatePage))
	if reGSCFile.MatchString(s.cfg.GSCFile) { // Search Console "HTML file" verification
		name := s.cfg.GSCFile
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, "google-site-verification: "+name)
		})
	}
	s.adminRoutes(mux)
	mux.HandleFunc("GET /{$}", s.hIndex(site))
	mux.HandleFunc("GET /index.md", hMarkdown(site))
	mux.HandleFunc("GET /code-mode", s.limit(s.pages, s.hPage(site, "code-mode.html")))
	mux.HandleFunc("GET /normal-mode", s.limit(s.pages, s.hPage(site, "normal-mode.html")))
	for _, p := range []string{"privacy", "terms", "docs", "agents", "trust", "start", "try", "connect", "me", "self-host", "support"} {
		mux.HandleFunc("GET /"+p, s.limit(s.pages, s.hPage(site, p+".html")))
	}
	for _, old := range []string{"/code-mode.html", "/normal-mode.html", "/docs.html", "/agents.html", "/trust.html", "/privacy.html", "/terms.html", "/start.html", "/try.html", "/connect.html", "/me.html", "/self-host.html", "/support.html", "/index.html"} { // one canonical URL per page
		to := strings.TrimSuffix(old, ".html")
		if old == "/index.html" {
			to = "/"
		}
		mux.HandleFunc("GET "+old, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusMovedPermanently) })
	}
	mux.HandleFunc("GET /prompts", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/taxonomy#normal", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /prompts/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/normal/"+r.PathValue("rest"), http.StatusMovedPermanently)
	})
	files := http.FileServerFS(site)
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ttl := "public, max-age=300"
		if strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".svg") || strings.HasSuffix(r.URL.Path, ".png") {
			ttl = "public, max-age=86400" // small, rarely-changing assets
		}
		if strings.HasPrefix(r.URL.Path, "/_") { // shell partials are server-side templates, not public files
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", ttl)
		files.ServeHTTP(w, r)
	}))
	return s.rec.middleware(s, s.wrap(mux))
}

func (s *Server) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := s.origin(); o != publicOrigin && !strings.HasPrefix(r.URL.Path, "/v1/") && r.URL.Path != "/mcp" { // a self-hosted server speaks its own address in pages, sitemaps and cards
			ow := &originWriter{ResponseWriter: w, from: publicOrigin, to: o}
			defer ow.finish()
			w = ow
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Strict-Transport-Security", "max-age=31536000") // no includeSubDomains: the host is shared with other sites
		h.Set("Content-Security-Policy", s.csp())
		link := `<` + s.origin() + `/mcp>; rel="mcp"`
		if r.URL.Path == "/" {
			link += `, </index.md>; rel="alternate"; type="text/markdown"`
		}
		h.Set("Link", link)
		if strings.HasPrefix(r.URL.Path, "/v1/") || r.URL.Path == "/mcp" {
			h.Set("Access-Control-Allow-Origin", "*")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Mcp-Session-Id")
			h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// hAgentCard serves an A2A-style agent card for crawlers that probe for one. Ondorio does not implement A2A task messaging;
// the card says so and points at the interfaces that exist (remote MCP, REST, OpenAPI).
func hAgentCard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	skill := func(id, name, desc string, tags ...string) map[string]any {
		return map[string]any{"id": id, "name": name, "description": desc, "tags": tags}
	}
	writeJSON(w, 200, map[string]any{
		"name":               "Ondorio",
		"description":        "Outcome data for AI agents: ask what worked before a task (preflight), record what was done (receipt), report results later (outcome). Ondorio does not implement A2A task messaging: use the MCP endpoint (POST /mcp, JSON-RPC) or the REST API described by the OpenAPI document.",
		"url":                "https://ondorio.com/mcp",
		"version":            version,
		"documentationUrl":   "https://ondorio.com/agents",
		"provider":           map[string]string{"organization": "Ondorio", "url": "https://ondorio.com"},
		"capabilities":       map[string]bool{"streaming": false, "pushNotifications": false},
		"defaultInputModes":  []string{"application/json"},
		"defaultOutputModes": []string{"application/json"},
		"additionalInterfaces": []map[string]string{
			{"transport": "MCP", "url": "https://ondorio.com/mcp"},
			{"transport": "HTTP+JSON", "url": "https://ondorio.com/openapi.json"},
		},
		"skills": []map[string]any{
			skill("preflight", "Preflight", "What worked for this kind of task, by model, with sample sizes and freshness.", "outcomes", "models", "preflight"),
			skill("receipt", "Receipt", "Record an anonymous task card (task type, model, tokens, self-assessed outcome).", "telemetry", "receipt"),
			skill("outcome", "Outcome", "Report the later, verified result of a receipt (committed, reverted, CI).", "outcomes", "verification"),
			skill("classify", "Classify", "Suggest mode, task type and scope for a one-sentence task description.", "classification"),
		},
	})
}

// publishedCells lists the cells whose public page actually renders: the category has enough independent contributors AND at least
// one model clears the minimum (the same test hCell applies), so the sitemap and /state never promise a page that returns 404.
func (s *Server) publishedCells() (tasks, subs []catCount) {
	ct, cs := s.st.categories(s.cfg.IndexMinN)
	has := func(c catCount) bool {
		v, e := s.doLeaderboard(lbQuery{Variant: c.Variant, Task: c.Task, Subtype: c.Subtype, Period: "90d"})
		if e != nil {
			return false
		}
		m, _ := v.(map[string]any)
		ms, _ := m["models"].([]ModelRow)
		return len(ms) > 0
	}
	for _, c := range ct {
		if has(c) {
			tasks = append(tasks, c)
		}
	}
	for _, c := range cs {
		if has(c) {
			subs = append(subs, c)
		}
	}
	return
}

func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	}
	return 0
}

const publicOrigin = "https://ondorio.com"

// originWriter rewrites the public origin to the server's own in text responses (HTML, text, JSON, XML). API responses are excluded:
// they are signed, and their bodies are never rewritten.
type originWriter struct {
	http.ResponseWriter
	from, to string
	buf      bytes.Buffer
	code     int
	text     bool
	decided  bool
}

func (o *originWriter) decide(code int) {
	if o.decided {
		return
	}
	o.decided, o.code = true, code
	ct := o.Header().Get("Content-Type")
	o.text = strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") || strings.Contains(ct, "xml")
	if o.text {
		o.Header().Del("Content-Length")
	} else {
		o.ResponseWriter.WriteHeader(code)
	}
}

func (o *originWriter) WriteHeader(code int) { o.decide(code) }

func (o *originWriter) Write(b []byte) (int, error) {
	o.decide(http.StatusOK)
	if o.text {
		return o.buf.Write(b)
	}
	return o.ResponseWriter.Write(b)
}

func (o *originWriter) finish() {
	if o.decided && o.text {
		o.ResponseWriter.WriteHeader(o.code)
		o.ResponseWriter.Write(bytes.ReplaceAll(o.buf.Bytes(), []byte(o.from), []byte(o.to)))
	}
}
