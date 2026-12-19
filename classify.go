package main

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
)

// Deterministic task classifier: a short description in, mode + task_type + subtype + scope buckets out.
// No model, no network calls, nothing stored or logged: the text is scored against a keyword lexicon and
// forgotten. It exists so any agent (installed or not) picks the same class for the same kind of work,
// which is what makes preflight matches precise.

type lexEntry struct {
	variant, task, sub string
	words              []string
	w                  float64
}

// Entries are "variant task/subtype: phrase|phrase". A phrase ending in * is a prefix match, otherwise a whole-word match.
// Subtype "-" scores the category only.
const lexSrc = `
code bugfix/-: bug*|fix*|broken|error*|fail*|regress*|defect|issue|diagnos*|debug*|troubleshoot*|not working|doesn t work|500|404
code bugfix/crash-or-exception: cannot read property|is not defined|is not a function|undefined|this error|the error|crash*|exception*|nullpointer*|stack trace|traceback|null pointer|segfault|panic*|unhandled|typeerror|keyerror|nullpointer
code bugfix/logic-error: wrong result|wrong output|incorrect*|off by one|miscalculat*|logic error|wrong value|returns wrong
code bugfix/regression: regress*|used to work|stopped working|broke after|broken since
code bugfix/race-condition: race condition|deadlock*|concurren*|thread safe*|data race|flicker*
code bugfix/performance-bug: slow|latency|timeout*|memory leak|leak*|high cpu|n+1|too slow|too often|re render*|rerender*|lag*
code bugfix/security-fix: vulnerab*|cve|xss|sql injection|csrf|exploit*|sanitiz*|security fix
code bugfix/flaky-test: flaky|intermittent*|sometimes fails|non deterministic
code bugfix/ui-glitch: css|layout|misaligned|overflow*|rendering|styling|responsive|ui bug|alignment
code bugfix/data-corruption: corrupt*|duplicate rows|data loss|lost data|inconsistent data|wrong data
code feature/-: add|adds|implement*|new feature|build|support for|create|introduce|script*|function*|program|automat*|regex|a regex|regex to|sql query|sql|app|website|bot
code feature/api-endpoint: endpoint*|rest api|graphql|route|routes|handler|api
code feature/ui-component: component*|page|screen|form|modal|dashboard|widget|button|frontend
code feature/data-model: schema|data model|table|entity|column|field|model
code feature/integration: integrat*|webhook*|third party|stripe|oauth|sso|slack|sdk|connector|plugin
code feature/cli-command: cli|command line|subcommand*|flag|terminal command
code feature/auth-permissions: auth*|login|permission*|role*|rbac|jwt|session*|password*|2fa|mfa
code feature/background-job: cron|queue*|worker*|background job*|scheduler|async job*|batch job
code feature/config-flag: feature flag*|config*|setting*|toggle*|environment variable*|env var*
code refactor/-: refactor*|clean up|cleanup|restructur*|reorganiz*|simplif*|tidy
code refactor/rename-or-move: rename*|move|moving|relocat*|reorganize files
code refactor/extract-or-split: extract*|split|break up|decompos*|modulari*|pull out|separate out
code refactor/dedupe: dedup*|duplicate code|duplication|dry|consolidat*|merge similar
code refactor/restructure-layers: layer*|architecture|hexagonal|clean architecture|separation of concerns|restructur*
code refactor/modernize-syntax: moderniz*|async await|es6|type hints|lambda*|deprecated syntax|newer syntax
code refactor/type-hardening: types|typing|type safe*|strict mode|mypy|any type|type annotations
code refactor/performance-tuning: optimi*|speed up|faster|cach*|reduce allocations|performance
code refactor/dependency-swap: replace library|swap library|switch from|drop dependency|replace * with|migrate off
code refactor/delete-dead-code: dead code|unused|remove unused|delete obsolete|prune|cruft
code test/-: test*|spec|specs|coverage|pytest|jest|junit|vitest
code test/unit: unit test*|unit|mock*|stub*
code test/integration: integration test*|contract test*|integration
code test/end-to-end: e2e|end to end|playwright|cypress|selenium
code test/coverage-gap: coverage|untested|missing tests|increase coverage|no tests
code test/fix-broken-tests: failing test*|broken test*|fix test*|tests fail*|update tests|tests are red
code migration/-: migrat*|upgrade*|port|porting|convert*|move to
code migration/framework-upgrade: framework|major version|upgrade|bump|angular|rails|django|spring boot|react 18|vue 3
code migration/language-port: port to|rewrite in|convert to|js to ts|to typescript|to rust|to go|python 2|to kotlin
code migration/database-schema: schema migration|alter table|database migration|backfill*|postgres to|mysql to|db migration
code migration/cloud-or-infra: cloud|aws|gcp|azure|kubernetes|k8s|lift and shift|serverless|on prem
code migration/library-upgrade: library|package|dependency|dependencies|version bump|deprecat*
code docs/-: document*|readme|docs|docstring*|changelog|guide|tutorial
code docs/readme-guides: readme|guide|tutorial|how to|getting started|onboarding|contributing
code docs/api-reference: api reference|openapi|swagger|reference docs|endpoint docs
code docs/code-comments: docstring*|comment*|jsdoc|javadoc|inline docs|annotate
code docs/changelog: changelog|release notes
code infra/-: pipeline*|docker*|deploy*|terraform|helm|kubernetes|github actions|monitor*|infra*
code infra/ci-cd: ci|cd|pipeline*|github actions|gitlab ci|jenkins|workflow*
code infra/containers: docker*|container*|compose|dockerfile|helm|image
code infra/iac: terraform|pulumi|cloudformation|ansible|iac|infrastructure as code
code infra/observability: logging|logs|metrics|tracing|monitor*|alert*|grafana|datadog|opentelemetry|sentry
code infra/dependency-management: dependabot|renovate|lockfile|pin version*|vendoring
code review/-: review*|audit*
code review/pull-request: pull request|pr|code review|review this diff|review the diff
code review/security-audit: security audit|threat model*|pentest*|vulnerability scan
code review/architecture: architecture review|design review|adr|system design

normal writing/-: write|writing|draft*|essay|article|blog|post|email|letter|text
normal writing/draft: draft*|compose|first version|blog post|article|birthday message|wedding speech|speech|toast|greeting*|escrib*|redact*|schreib*|ecri*|rediger*|scrivi*|correo|courriel|email para|carta
normal writing/rewrite-edit: rewrite*|edit*|improve|polish|rephrase|revise|reword|verbessern|mejora*|ameliorer
normal writing/summarize: summar*|tldr|tl dr|condense|shorten|key points|recap|resumen|resumir|resumo|zusammenfass*|resumer
normal writing/proofread: proofread*|grammar|typo*|spell*|copyedit*|corrige*|korrigier*
normal writing/tone-adjust: tone|formal|friendly|casual|more professional|softer
normal writing/outline: outline*|structure of|table of contents|skeleton
normal research/-: research*|find out|look up|investigate|sources|literature
normal research/literature-scan: literature|papers|studies|academic|citations|survey of
normal research/fact-finding: fact*|who is|when did|how many|what is the|statistics
normal research/compare-options: compare*|versus|vs|alternatives|which is better|options for|best|top rated|worth it|cheapest|recommendation*
normal research/market-scan: market|competitor*|industry|landscape|trends|pricing of
normal research/explain-topic: explain*|overview|what does|how does|background on
normal analysis/-: analy*|assess*|evaluate*|reason*|decide|decision
normal analysis/critique: critique*|feedback on|review my|weaknesses|poke holes|devil s advocate
normal analysis/pros-cons: pros and cons|trade offs|tradeoffs|advantages|disadvantages
normal analysis/root-cause: root cause|why did|why is|what went wrong|postmortem|post mortem
normal analysis/forecast: forecast*|predict*|projection*|estimate*|scenario*
normal analysis/decision-support: should i|should we|recommend*|choose between|decision
normal data/-: data|csv|spreadsheet|table|excel|rows|dataset
normal data/extract-fields: extract fields|pull out fields|parse|scrape|fields from|extract names|extract all|extract * from|invoice*|into a table|from these
normal data/classify-label: classify*|label*|categor*|tag|sentiment|triage
normal data/clean-transform: clean*|normalize*|dedupe|transform|reformat|convert
normal data/analyze-table: pivot|aggregate*|summarize the table|trends in|outliers
normal data/formula-or-query: formula*|excel formula|vlookup|google sheets|pivot table
normal planning/-: plan*|schedule|roadmap|strategy|organize
normal planning/project-plan: project plan|milestone*|work breakdown|timeline|roadmap
normal planning/schedule: schedule|calendar|agenda|itinerary|time block*
normal planning/strategy: strategy|go to market|okr*|vision|positioning
normal planning/checklist: checklist*|to do|todo|steps to|packing list
normal support/-: customer|support|ticket*|complaint*|helpdesk|reply to
normal support/reply-draft: reply|respond|response to|answer the customer|draft a reply
normal support/triage: triage|prioritize tickets|route ticket*|categorize tickets
normal support/knowledge-answer: faq|knowledge base|help article|answer questions
normal education/-: teach*|learn*|student*|lesson*|course|tutor*|quiz*|study*|exam*|homework
normal education/explain: explain*|eli5|simple terms|walk me through|help me understand
normal education/quiz-generate: study guide*|quiz*|flashcard*|practice questions|exam questions|test me
normal education/lesson-plan: lesson plan*|curriculum|syllabus|course outline
normal education/tutor-dialogue: tutor*|socratic|coach me|practice conversation
normal marketing/-: marketing|campaign*|brand|advert*|promo*|seo|landing page|newsletter
normal marketing/ad-copy: ad copy|ads|headline*|tagline*|slogan*|advert*|product description*|descriptions for|listing*|copy for
normal marketing/seo-content: seo|keywords|meta description|search ranking|content brief
normal marketing/social-post: social|social media|tweet*|tweet thread|linkedin|linkedin post|instagram|instagram post|post for|post about|announce*
normal marketing/email-campaign: newsletter|email campaign|drip|subject line*|cold email
normal design/-: design*|logo|brand name|creative|ideas
normal design/naming: naming|brand name|product name|startup name|names for|name for|name my|name ideas
normal design/concept-ideas: brainstorm*|ideas|concept*|creative direction|moodboard
normal design/ui-copy: ui copy|microcopy|button text|error message*|onboarding text
normal design/ux-critique: ux|usability|user flow|wireframe*|heuristic
normal translation/-: translat*|localiz*|language|spanish|french|german|japanese|chinese
normal translation/translate: translat*|into english|into spanish|from french|to german|traduc*|traduz*|uebersetz*|traduire|traduci
normal translation/localize: localiz*|locale|cultural|adapt for
normal operations/-: process|policy|procedure|meeting|sop|workflow|compliance
normal operations/process-doc: process doc*|sop|runbook*|procedure*|standard operating
normal operations/policy-draft: policy|policies|terms|guidelines|code of conduct|handbook
normal operations/meeting-notes: meeting*|minutes|action items|transcript|notes from
normal career/-: career|job|jobs|hiring|recruit*|salary|promotion|linkedin profile
normal career/resume-cv: resume|resume for|my resume|cv|curriculum vitae|lebenslauf|curriculum
normal career/cover-letter: cover letter*|application letter|motivation letter|anschreiben|carta de presentacion
normal career/interview-prep: interview*|mock interview|prepare for a job|salary negotiation|behavioral question*|interview questions
normal career/job-search: job search|job posting|job description|apply for|applications|networking
normal personal/-: family|friend*|personal|everyday
normal personal/trip-planning: trip|travel*|vacation|holiday|flight*|hotel*|itinerary|destination*|visit
normal personal/food-recipes: recipe*|meal*|cook*|chicken|rice|pasta|tonight|what to eat|dinner|lunch|breakfast|vegetarian|vegan|diet|ingredients|baking|sourdough
normal personal/shopping-advice: buy|iphone|pixel|samsung|camera|laptop|phone|headphones|gift*|which should i buy|best * for|deal*|review of|worth buying
normal personal/health-wellness: workout*|exercise*|fitness|sleep|stress|mental health|symptom*|nutrition|meditation
normal personal/life-advice: advice|relationship*|dating|difficult conversation|how do i tell|move out|budget my|habit*
normal legal-finance/-: legal|law|lawyer|finance|financial|accounting|tax*|budget*
normal legal-finance/contract-review: contract*|clause*|agreement|nda|lease|terms of service|liability|indemnit*|legal risk*
normal legal-finance/budgeting: budget*|expenses|savings|spreadsheet for money|cash flow|forecast spending|invest*
normal legal-finance/tax-accounting: tax|taxes|vat|accounting|bookkeeping|deduction*|invoice reconcil*|payroll
normal legal-finance/business-docs: invoice template|business plan|proposal|quote|terms and conditions|privacy policy
`

var lexicon []lexEntry

func init() {
	for _, line := range strings.Split(lexSrc, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		head, words, _ := strings.Cut(line, ": ")
		f := strings.Fields(head)
		task, sub, _ := strings.Cut(f[1], "/")
		w := 1.0
		if sub == "-" {
			w = 0.5 // generic category words count for less than a specific kind of work
		}
		if task == "bugfix" && sub == "-" {
			w = 1.5 // "fix", "bug", "broken", "error" state the intent; a topic word ("login", "api") must not outvote them
		}
		lexicon = append(lexicon, lexEntry{variant: f[0], task: task, sub: sub, words: strings.Split(words, "|"), w: w})
	}
}

var reNonAlnum = regexp.MustCompile(`[^a-z0-9+#]+`)

var accentFold = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ë", "e", "á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "ß", "ss", "æ", "ae", "œ", "oe")

func normText(s string) string {
	return " " + strings.TrimSpace(reNonAlnum.ReplaceAllString(accentFold.Replace(strings.ToLower(s)), " ")) + " "
}

// phrases that signal a non-code request even when technology words are present ("compare aws and gcp")
var normalHints = []string{"compare*", "versus", "vs", "which is better", "pros and cons", "should i", "should we", "best way to", "what is the best", "explain*", "my resume", "cover letter*"}

func lexHit(text, phrase string) bool {
	if strings.HasSuffix(phrase, "*") {
		return strings.Contains(text, " "+strings.TrimSuffix(phrase, "*"))
	}
	if strings.Contains(phrase, "*") { // "replace * with": any single word between
		a, b, _ := strings.Cut(phrase, "*")
		i := strings.Index(text, " "+strings.TrimSpace(a)+" ")
		return i >= 0 && strings.Contains(text[i:], " "+strings.TrimSpace(b)+" ")
	}
	return strings.Contains(text, " "+phrase+" ")
}

// stack tokens recognised in text (code mode)
var stackWords = map[string]string{
	"typescript": "typescript", "javascript": "javascript", "python": "python", "golang": "go", "rust": "rust", "java": "java", "kotlin": "kotlin",
	"swift": "swift", "ruby": "ruby", "php": "php", "c#": "csharp", "c++": "cpp", "react": "react", "vue": "vue", "angular": "angular", "svelte": "svelte",
	"next.js": "nextjs", "nextjs": "nextjs", "next js": "nextjs", "node.js": "node", "nodejs": "node", "node js": "node", "django": "django", "flask": "flask",
	"fastapi": "fastapi", "rails": "rails", "spring": "spring", "express": "express", "postgres": "postgres", "postgresql": "postgres", "mysql": "mysql",
	"sqlite": "sqlite", "mongodb": "mongodb", "redis": "redis", "kafka": "kafka", "docker": "docker", "kubernetes": "kubernetes", "k8s": "kubernetes",
	"terraform": "terraform", "aws": "aws", "gcp": "gcp", "azure": "azure", "graphql": "graphql", "sql": "sql", "tailwind": "tailwind", "css": "css",
	"html": "html", "bash": "bash", "go": "go",
}

var codeHints = []string{"module*", "controller*", "service*", "file", "files", "logic", "handler*", "code", "function*", "method*", "class", "repo", "repository", "commit*", "branch*", "compile*", "api", "endpoint*", "json", "build",
	"deploy*", "git", "pull request", "server", "script*", "python", "variable*", "library", "dependency", "dependencies", "database", "backend", "frontend", "component*", "bug*", "stack trace", "unit test*", "regex"}

type Classification struct {
	Variant, TaskType, Subtype string
	Confidence                 string
	Alternatives               []map[string]any
}

type classifyReq struct {
	Text         string `json:"text"`
	FilesChanged *int   `json:"files_changed"`
	LinesChanged *int   `json:"lines_changed"`
	InputTokens  *int   `json:"input_tokens"`
}

func bucketFiles(n int) string {
	switch {
	case n <= 1:
		return "1"
	case n <= 3:
		return "2-3"
	case n <= 10:
		return "4-10"
	case n <= 30:
		return "11-30"
	}
	return "31+"
}

func bucketLOC(n int) string {
	switch {
	case n < 20:
		return "1-19"
	case n < 100:
		return "20-99"
	case n < 400:
		return "100-399"
	case n < 1500:
		return "400-1499"
	}
	return "1500+"
}

func bucketInput(n int) string {
	switch {
	case n < 1000:
		return "<1k"
	case n < 10000:
		return "1k-10k"
	case n < 50000:
		return "10k-50k"
	case n < 200000:
		return "50k-200k"
	}
	return "200k+"
}

var vagueWords = []string{"something", "somehow", "maybe", "whatever", "stuff", "things", "somewhat", "not sure", "i guess", "kind of"}
var clearWords = []string{"must", "should", "acceptance", "when", "expected", "given", "so that", "exactly", "requirement*", "returns", "only"}

func (s *Server) doClassify(q classifyReq) (any, *apiErr) {
	q.Text = strings.TrimSpace(q.Text)
	if len(q.Text) < 3 || len(q.Text) > 500 {
		return nil, bad("text must be 3-500 characters (a one-sentence description of the task; do not include code, secrets or customer data)")
	}
	text := normText(q.Text)
	type key struct{ v, t, s string }
	subScore := map[key]float64{}
	subOrder := map[key]int{}
	gen := map[[2]string]float64{}
	for idx, e := range lexicon {
		sc := 0.0
		for _, p := range e.words {
			if lexHit(text, p) {
				l := float64(len(strings.Fields(p)))
				sc += e.w * (1 + 0.5*(l-1))
			}
		}
		sc = min(sc, 3*e.w+1) // many synonyms in one entry should not dominate
		if sc == 0 {
			continue
		}
		if e.sub == "-" {
			gen[[2]string{e.variant, e.task}] += sc
		} else {
			k := key{e.variant, e.task, e.sub}
			subScore[k] = sc
			subOrder[k] = idx
		}
	}
	// a category scores its generic words plus its single best kind of work (not the sum of every kind)
	catScore := map[[2]string]float64{}
	for c, v := range gen {
		catScore[c] = v
	}
	for k, v := range subScore {
		c := [2]string{k.v, k.t}
		best := 0.0
		for k2, v2 := range subScore {
			if k2.v == k.v && k2.t == k.t && v2 > best {
				best = v2
			}
		}
		_ = v
		catScore[c] = gen[c] + best
	}
	scores := subScore
	// mode: code hints, known stack words and counts nudge toward code
	codeBias := 0.0
	for _, h := range codeHints {
		if lexHit(text, h) {
			codeBias += 0.7
		}
	}
	var stack []string
	seen := map[string]bool{}
	for w, tok := range stackWords {
		if lexHit(text, w) && !seen[tok] && len(stack) < 8 {
			seen[tok] = true
			stack = append(stack, tok)
		}
	}
	sort.Strings(stack)
	codeBias += 0.8 * float64(len(stack))
	if q.FilesChanged != nil || q.LinesChanged != nil {
		codeBias += 3
	}
	if regexp.MustCompile(`\b\w+\.(go|py|ts|tsx|js|jsx|java|rb|rs|php|cs|cpp|c|h|sql|yaml|yml|json|toml)\b`).MatchString(strings.ToLower(q.Text)) {
		codeBias += 2
	}
	normBias := 0.0
	for _, h := range normalHints {
		if lexHit(text, h) {
			normBias += 1.2
		}
	}
	var codeTop, normTop float64
	for c, v := range catScore {
		if c[0] == variantCode && v > codeTop {
			codeTop = v
		}
		if c[0] == variantGeneral && v > normTop {
			normTop = v
		}
	}
	variant := variantGeneral
	if codeTop+codeBias >= normTop+normBias+1 {
		variant = variantCode
	}
	// best category then best subtype within the chosen mode
	type cs struct {
		task string
		v    float64
	}
	var cats []cs
	for c, v := range catScore {
		if c[0] == variant {
			cats = append(cats, cs{c[1], v})
		}
	}
	sort.Slice(cats, func(i, j int) bool {
		if cats[i].v != cats[j].v {
			return cats[i].v > cats[j].v
		}
		return cats[i].task < cats[j].task
	})
	task, sub, conf := "other", "other", "none"
	var alts []map[string]any
	if len(cats) > 0 {
		task = cats[0].task
		top := cats[0].v
		second := 0.0
		if len(cats) > 1 {
			second = cats[1].v
		}
		switch {
		case top >= 3 && top >= 1.5*second:
			conf = "high"
		case top >= 1:
			conf = "medium"
		default:
			conf = "low"
		}
		var subs []cs
		for k, v := range scores {
			if k.v == variant && k.t == task {
				subs = append(subs, cs{k.s, v})
			}
		}
		sort.Slice(subs, func(i, j int) bool {
			if subs[i].v != subs[j].v {
				return subs[i].v > subs[j].v
			}
			return subOrder[key{variant, task, subs[i].task}] < subOrder[key{variant, task, subs[j].task}] // lexicon order breaks ties
		})
		if len(subs) > 0 {
			sub = subs[0].task
		}
		if len(subs) == 0 || (len(subs) > 1 && subs[0].v < 1.3*subs[1].v && conf == "high") {
			conf = map[bool]string{true: "medium", false: conf}[len(subs) > 0]
		}
		for _, c := range cats[1:min(len(cats), 3)] {
			alts = append(alts, map[string]any{"task_type": c.task, "score": r3(c.v)})
		}
	}
	// the wrong mode is a real possibility when the margin is thin
	if conf != "none" && variant == variantGeneral && codeTop > 0 && codeTop+codeBias >= normTop {
		alts = append(alts, map[string]any{"variant": variantCode, "score": r3(codeTop + codeBias)})
	}
	if !in(subtypesFor(variant, task), sub) {
		sub = "other"
	}

	// context suggestions (hints, not facts)
	ctx := map[string]any{}
	vague, clear := 0, 0
	for _, w := range vagueWords {
		if lexHit(text, w) {
			vague++
		}
	}
	for _, w := range clearWords {
		if lexHit(text, w) {
			clear++
		}
	}
	switch {
	case vague >= 2 || len(q.Text) < 25:
		ctx["spec"] = "vague"
	case clear >= 3 || len(q.Text) > 220:
		ctx["spec"] = "clear"
	default:
		ctx["spec"] = "partial"
	}
	if variant == variantGeneral {
		switch {
		case lexHit(text, "search the web") || lexHit(text, "latest") || lexHit(text, "look up") || lexHit(text, "current"):
			ctx["grounding"] = "search"
		case lexHit(text, "attached") || lexHit(text, "this document") || lexHit(text, "below") || lexHit(text, "based on the") || lexHit(text, "using this"):
			ctx["grounding"] = "provided"
		default:
			ctx["grounding"] = "none"
		}
	}
	scope := map[string]any{}
	if variant == variantCode {
		if q.FilesChanged != nil && *q.FilesChanged > 0 {
			scope["files"] = bucketFiles(*q.FilesChanged)
		}
		if q.LinesChanged != nil && *q.LinesChanged > 0 {
			scope["loc"] = bucketLOC(*q.LinesChanged)
		}
	} else if q.InputTokens != nil && *q.InputTokens >= 0 {
		scope["input"] = bucketInput(*q.InputTokens)
	}
	pf := map[string]any{"variant": variant, "task_type": task}
	if sub != "other" {
		pf["subtype"] = sub
	}
	if len(stack) > 0 && variant == variantCode {
		pf["stack"] = stack
	}
	for k, v := range scope {
		pf[k] = v
	}
	if v, ok := ctx["spec"]; ok {
		pf["spec"] = v
	}
	if v, ok := ctx["grounding"]; ok {
		pf["grounding"] = v
	}
	out := map[string]any{"variant": variant, "task_type": task, "subtype": sub, "confidence": conf,
		"scope": scope, "context": ctx, "preflight_params": pf,
		"alternatives": nzAlt(alts),
		"note":         "Heuristic classification from keywords. Override any field you know better; the description was not stored."}
	if variant == variantCode {
		out["stack"] = nzStr(stack)
	}
	return envelope("ondorio.classification", out), nil
}

func nzAlt(a []map[string]any) []map[string]any {
	if a == nil {
		return []map[string]any{}
	}
	return a
}

func nzStr(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

func (s *Server) hClassify(w http.ResponseWriter, r *http.Request) {
	var q classifyReq
	if e := decode(r, &q); e != nil {
		writeErr(w, e)
		return
	}
	v, e := s.doClassify(q)
	if e != nil {
		writeErr(w, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.writeSigned(w, r, 200, v)
}
