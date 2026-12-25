package main

import (
	"regexp"
	"sort"
	"strings"
)

// Fixed vocabularies. Anything agents receive back comes from these tables,
// never from contributor-supplied free text.
var taskTypes = []string{"bugfix", "feature", "refactor", "test", "migration", "docs", "infra", "review", "other"}
var sizes = []string{"S", "M", "L", "XL"}
var selfOutcomes = []string{"success", "partial", "fail", "unknown"} // unknown: no evidence either way (imported history); carries no weight

var approachTags = map[string]string{
	"plan-first":         "Wrote a plan before editing code",
	"tests-first":        "Wrote or ran tests before implementing",
	"small-steps":        "Worked in small verified increments",
	"read-before-edit":   "Read surrounding code before changing it",
	"subagents":          "Delegated sub-tasks to sub-agents",
	"iterative-review":   "Reviewed own diff before finishing",
	"one-shot":           "Implemented in a single pass",
	"spec-driven":        "Worked from a written spec",
	"refactor-then-test": "Refactored first, then added tests",
	"bisect-debug":       "Used bisection to locate the fault",
}

var failureTags = map[string]string{
	"flaky-tests":      "Flaky tests obscured results",
	"scope-creep":      "Changes grew beyond the task",
	"wrong-file-edits": "Edited the wrong files",
	"type-errors":      "Type errors remained",
	"hallucinated-api": "Used APIs that do not exist",
	"context-overflow": "Ran out of context window",
	"lint-failures":    "Lint or format checks failed",
	"build-break":      "Broke the build",
	"reverted":         "Change was reverted",
	"timeout":          "Task exceeded time budget",
}

var (
	reModel   = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/@-]{1,63}$`)
	reHarness = regexp.MustCompile(`^[a-z0-9][a-z0-9._@-]{1,47}$`)
	reStack   = regexp.MustCompile(`^[a-z0-9][a-z0-9.+#_-]{0,31}$`)
	reHash    = regexp.MustCompile(`^[a-f0-9]{16,64}$`)
	reRecID   = regexp.MustCompile(`^rc_[a-z2-7]{16}$`)
)

func in(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]string) []string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

// stackAliases folds common spellings of one language or framework into a single canonical token, so "ts" and "typescript" are
// one stack. Without it a minimum of three independent contributors per result is reached later than it should be.
var stackAliases = map[string]string{
	".net": "dotnet",
	"ts":   "typescript", "tsx": "typescript", "js": "javascript", "jsx": "javascript", "node": "nodejs", "node.js": "nodejs",
	"py": "python", "python3": "python", "golang": "go", "rs": "rust", "rb": "ruby", "kt": "kotlin", "cs": "csharp", "c#": "csharp",
	"cpp": "c++", "next": "nextjs", "next.js": "nextjs", "nuxt": "nuxtjs", "nuxt.js": "nuxtjs", "react.js": "react", "reactjs": "react",
	"vue.js": "vue", "vuejs": "vue", "angularjs": "angular", "postgresql": "postgres", "pg": "postgres", "k8s": "kubernetes",
	"tf": "terraform", "mongo": "mongodb", "express.js": "express", "expressjs": "express", "svelte-kit": "sveltekit",
}

// normStack lowercases a stack token and maps it to its canonical spelling.
func normStack(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	if c, ok := stackAliases[t]; ok {
		return c
	}
	return t
}
