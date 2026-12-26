package main

// Two variants share one pipeline (card -> receipt -> outcome -> aggregate):
//
//	code     coding agents. Classified by task_type + subtype + scope (files changed, lines changed,
//	         layers touched) + stack. Outcomes verified from git/CI.
//	general  everything else: prompts and non-code tasks. Classified by domain (stored in task_type) +
//	         kind (stored in subtype) + input size + output kind. Outcomes: accepted / edited / reused.
//
// "size M refactor" was too coarse to be useful, so a card now says *what kind* of refactor it was and
// *how much* changed, and preflight falls back from the most specific match to broader ones until enough
// independent contributors exist.

import "strings"

const (
	variantCode    = "code"
	variantGeneral = "normal"
)

var variants = []string{variantCode, variantGeneral}

// normVariant accepts the old name "general" for normal mode.
func normVariant(v string) string {
	if v == "general" {
		return variantGeneral
	}
	return v
}

// Context dimensions: facts about how the work was set up that change how hard it is, independent of size.
var specLevels = []string{"clear", "partial", "vague"}                        // both: how well the task was specified up front
var autonomyLevels = []string{"one-shot", "guided", "interactive"}            // both: how much the human steered
var groundingLevels = []string{"none", "provided", "search"}                  // normal: were sources supplied or looked up
var audienceKinds = []string{"self", "team", "customers", "public", "expert"} // normal: who reads the output

// Ctx are the optional context filters of a query.
type Ctx struct{ Spec, Autonomy, Grounding, Audience string }

func (c Ctx) any() bool {
	return c.Spec != "" || c.Autonomy != "" || c.Grounding != "" || c.Audience != ""
}

func checkCtx(variant string, c Ctx) *apiErr {
	for _, d := range []struct {
		name, v string
		allowed []string
		normal  bool
	}{{"spec", c.Spec, specLevels, false}, {"autonomy", c.Autonomy, autonomyLevels, false},
		{"grounding", c.Grounding, groundingLevels, true}, {"audience", c.Audience, audienceKinds, true}} {
		if d.v == "" {
			continue
		}
		if d.normal && variant != variantGeneral {
			return bad("%s is only for normal mode", d.name)
		}
		if !in(d.allowed, d.v) {
			return bad("%s must be one of %v", d.name, d.allowed)
		}
	}
	return nil
}

// ---------- code ----------

var codeSubtypes = map[string][]string{
	"bugfix":    {"crash-or-exception", "logic-error", "regression", "race-condition", "performance-bug", "security-fix", "flaky-test", "ui-glitch", "data-corruption", "other"},
	"feature":   {"api-endpoint", "ui-component", "data-model", "integration", "cli-command", "auth-permissions", "background-job", "config-flag", "other"},
	"refactor":  {"rename-or-move", "extract-or-split", "dedupe", "restructure-layers", "modernize-syntax", "type-hardening", "performance-tuning", "dependency-swap", "delete-dead-code", "other"},
	"test":      {"unit", "integration", "end-to-end", "coverage-gap", "fix-broken-tests", "other"},
	"migration": {"framework-upgrade", "language-port", "database-schema", "cloud-or-infra", "library-upgrade", "other"},
	"docs":      {"readme-guides", "api-reference", "code-comments", "changelog", "other"},
	"infra":     {"ci-cd", "containers", "iac", "observability", "dependency-management", "other"},
	"review":    {"pull-request", "security-audit", "architecture", "other"},
	"other":     {"other"},
}

var fileBuckets = []string{"1", "2-3", "4-10", "11-30", "31+"}
var locBuckets = []string{"1-19", "20-99", "100-399", "400-1499", "1500+"}
var codeLayers = []string{"frontend", "backend", "database", "infra", "tests", "docs", "config", "mobile", "build"}

// ---------- general (prompts / non-code) ----------

var generalDomains = []string{"writing", "research", "analysis", "data", "planning", "support", "education", "marketing", "design", "translation", "operations", "career", "personal", "legal-finance", "other"}

var generalKinds = map[string][]string{
	"writing":       {"draft", "rewrite-edit", "summarize", "proofread", "tone-adjust", "outline", "other"},
	"research":      {"literature-scan", "fact-finding", "compare-options", "market-scan", "explain-topic", "other"},
	"analysis":      {"critique", "pros-cons", "root-cause", "forecast", "decision-support", "other"},
	"data":          {"extract-fields", "classify-label", "clean-transform", "analyze-table", "formula-or-query", "other"},
	"planning":      {"project-plan", "schedule", "strategy", "checklist", "other"},
	"support":       {"reply-draft", "triage", "knowledge-answer", "other"},
	"education":     {"explain", "quiz-generate", "lesson-plan", "tutor-dialogue", "other"},
	"marketing":     {"ad-copy", "seo-content", "social-post", "email-campaign", "other"},
	"design":        {"naming", "concept-ideas", "ui-copy", "ux-critique", "other"},
	"translation":   {"translate", "localize", "other"},
	"operations":    {"process-doc", "policy-draft", "meeting-notes", "other"},
	"career":        {"resume-cv", "cover-letter", "interview-prep", "job-search", "other"},
	"personal":      {"trip-planning", "food-recipes", "shopping-advice", "health-wellness", "life-advice", "other"},
	"legal-finance": {"contract-review", "budgeting", "tax-accounting", "business-docs", "other"},
	"other":         {"other"},
}

var inputBuckets = []string{"<1k", "1k-10k", "10k-50k", "50k-200k", "200k+"} // tokens of input/context
var outputKinds = []string{"short-text", "long-form", "structured-data", "table", "list-outline", "message", "other"}

var generalApproachTags = map[string]string{
	"role-given":         "Gave the model a role or persona",
	"examples-given":     "Included worked examples in the prompt",
	"step-by-step":       "Asked for step-by-step reasoning",
	"constraints-listed": "Listed explicit constraints or requirements",
	"format-specified":   "Specified the exact output format",
	"sources-provided":   "Supplied source material to work from",
	"decomposed":         "Split the task into smaller prompts",
	"critique-loop":      "Asked the model to critique and revise its output",
	"iterated":           "Refined the prompt over several turns",
	"tools-used":         "Used tools such as search or code execution",
	"audience-specified": "Described the target audience",
	"length-specified":   "Specified the desired length",
}

var generalFailureTags = map[string]string{
	"hallucinated-facts":  "Output contained invented facts",
	"ignored-constraints": "Ignored stated constraints",
	"wrong-format":        "Output was in the wrong format",
	"too-generic":         "Output was too generic to use",
	"off-topic":           "Drifted away from the request",
	"too-long":            "Output was longer than needed",
	"context-overflow":    "Ran out of context window",
	"inconsistent":        "Contradicted itself or earlier turns",
	"outdated-info":       "Relied on outdated information",
	"tone-mismatch":       "Tone did not fit the audience",
}

// ---------- per-variant lookups ----------

func approachFor(variant string) map[string]string {
	if variant == variantGeneral {
		return generalApproachTags
	}
	return approachTags
}

func failuresFor(variant string) map[string]string {
	if variant == variantGeneral {
		return generalFailureTags
	}
	return failureTags
}

func categoriesFor(variant string) []string {
	if variant == variantGeneral {
		return generalDomains
	}
	return taskTypes
}

func subtypesFor(variant, category string) []string {
	if variant == variantGeneral {
		return generalKinds[category]
	}
	return codeSubtypes[category]
}

// inferVariant resolves a missing variant the way a stored v2 card does, so a query reads the data such a card lands in:
// a task type of normal mode (including "other", which both modes have) is normal, anything else is code.
func inferVariant(v, category string) string {
	v = normVariant(v)
	if v != "" {
		return v
	}
	if in(generalDomains, category) {
		return variantGeneral
	}
	return variantCode
}

func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

// deriveSize turns scope into the coarse S/M/L/XL used for fallbacks and old clients.
func deriveSize(variant string, sc *Scope) string {
	if variant == variantGeneral {
		switch indexOf(inputBuckets, sc.Input) {
		case 0:
			return "S"
		case 1:
			return "M"
		case 2:
			return "L"
		case 3, 4:
			return "XL"
		}
		return ""
	}
	fi, li := indexOf(fileBuckets, sc.Files), indexOf(locBuckets, sc.LOC)
	if fi < 0 && li < 0 {
		return ""
	}
	m := max(fi, li)
	return []string{"S", "S", "M", "L", "XL"}[m]
}

func humanize(s string) string { return strings.ReplaceAll(s, "-", " ") }

var categoryBlurb = map[string]string{
	"bugfix": "Finding and fixing faults", "feature": "Building new capabilities", "refactor": "Restructuring code without changing behaviour",
	"test": "Writing or repairing tests", "migration": "Moving between frameworks, languages or platforms", "docs": "Writing documentation",
	"infra": "Build, deploy and infrastructure work", "review": "Reviewing code or designs", "other": "Anything else",
	"writing": "Drafting, editing and summarising text", "research": "Finding and comparing information", "analysis": "Reasoning about a problem or decision",
	"data": "Extracting, labelling and transforming data", "planning": "Plans, schedules and strategy", "support": "Customer and user support replies",
	"education": "Explaining, teaching and quizzing", "marketing": "Marketing copy and campaigns", "design": "Naming, concepts and interface copy",
	"translation": "Translating and localising", "operations": "Processes, policies and meeting notes",
	"career": "Resumes, cover letters, interviews and job search", "personal": "Travel, food, shopping, health and everyday advice",
	"legal-finance": "Contracts, budgets, taxes and business paperwork",
}
