package main

import (
	"strings"
	"testing"
)

// The results page ranks models with an interval bar, explains the columns in place and cross-links; none of it needs JavaScript.
func TestResultsPageLayout(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	key := register(t, ts.URL)
	post(t, ts.URL+"/v1/receipts", key, codeCard("extract-or-split", "2-3", "100-399", "model-a"))
	s.cache = map[string]cacheEnt{}
	// one report: counts only, no success rate and no rank
	_, body, _ := get(t, ts.URL+"/code/refactor/extract-or-split", googlebot)
	if !strings.Contains(body, "too few to rank") || strings.Contains(body, `class="ib-pt"`) || strings.Contains(body, `class="big"`) {
		t.Error("a single report must not be shown as a ranked success rate")
	}
	if !strings.Contains(body, earlyStatement) {
		t.Error("results page must say the data is early")
	}
	other := register(t, ts.URL)
	for _, k := range []string{key, other} {
		post(t, ts.URL+"/v1/receipts", k, codeCard("extract-or-split", "2-3", "100-399", "model-a"))
	}
	s.cache = map[string]cacheEnt{}
	code, body, _ := get(t, ts.URL+"/code/refactor/extract-or-split", googlebot)
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	for _, want := range []string{
		`<ol class="rank">`, "model-a", `class="ib" role="img"`, `class="ib-pt"`, "How to read this", "independent contributors", "More detail", "client-checked: ", "Behind the contributor figure", "Distinct repositories: ",
		"Ask this from your agent", `/v1/preflight?variant=code&amp;task_type=refactor&amp;subtype=extract-or-split`, "All refactor results", `href="/code/refactor"`,
		`class="skip"`, `<footer>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("results page missing %q", want)
		}
	}
	if strings.Contains(body, "<table") || strings.Contains(body, "<script>") {
		t.Error("results page should use ranked rows and no inline script")
	}
}
