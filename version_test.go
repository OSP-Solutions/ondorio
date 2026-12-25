package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Every place that states a version must agree with the npm client's package.json, so a release cannot ship with stale metadata.
func TestVersionsAgree(t *testing.T) {
	read := func(p string, path ...string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for _, k := range path {
			switch x := v.(type) {
			case map[string]any:
				v = x[k]
			case []any:
				v = x[int(k[0]-'0')]
			}
		}
		s, _ := v.(string)
		return s
	}
	want := read("client/package.json", "version")
	if want != version {
		t.Errorf("client/package.json %q != server version const %q", want, version)
	}
	for name, got := range map[string]string{
		"site/openapi.json":                     read("site/openapi.json", "info", "version"),
		"site/.well-known/mcp.json":             read("site/.well-known/mcp.json", "version"),
		"site/.well-known/mcp/server-card.json": read("site/.well-known/mcp/server-card.json", "serverInfo", "version"),
		"registry/server.json":                  read("registry/server.json", "version"),
		"registry/server.json packages[0]":      read("registry/server.json", "packages", "0", "version"),
		"plugins/ondorio plugin.json":           read("plugins/ondorio/.claude-plugin/plugin.json", "version"),
	} {
		if got != want {
			t.Errorf("%s says %q, want %q", name, got, want)
		}
	}
	ts, _ := testServer(t, 3)
	defer ts.Close()
	_, body, _ := get(t, ts.URL+"/.well-known/agent-card.json", "")
	if !strings.Contains(body, `"version":"`+want+`"`) && !strings.Contains(body, `"version": "`+want+`"`) {
		t.Errorf("agent card version differs from %s", want)
	}
	_, mc := call(t, "POST", ts.URL+"/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if !strings.Contains(string(mustJSON(mc)), `"version":"`+want+`"`) {
		t.Errorf("MCP serverInfo version differs from %s: %v", want, mc)
	}
}

// Every released version has a plain-words entry in CHANGELOG.md.
func TestChangelogHasTheCurrentVersion(t *testing.T) {
	b, err := os.ReadFile("CHANGELOG.md")
	if err != nil || !strings.Contains(string(b), "\n## "+version+" ") {
		t.Fatalf("CHANGELOG.md needs a \"## %s - date\" heading (%v)", version, err)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// The site says preflight answers are small ("a few hundred tokens"). Measure a populated answer: five models, several contributors each.
func TestPreflightAnswerIsSmall(t *testing.T) {
	ts, _ := testServer(t, 3)
	defer ts.Close()
	models := []string{"model-a", "model-b", "model-c", "model-d", "model-e"}
	for d := 0; d < 4; d++ {
		key := register(t, ts.URL)
		for _, m := range models {
			c := `{"v":1,"task_type":"refactor","stack":["typescript"],"size":"M","model":"` + m + `","harness":"claude-code","duration_s":600,"cost_usd_est":1.5,"approach":["plan-first"],"self_outcome":"success"}`
			if code, _ := call(t, "POST", ts.URL+"/v1/receipts", key, c); code != 201 {
				t.Fatalf("receipt %d", code)
			}
		}
	}
	_, body, _ := get(t, ts.URL+"/v1/preflight?variant=code&task_type=refactor&stack=typescript", "")
	if !strings.Contains(body, "model-e") {
		t.Fatalf("expected five model rows:\n%s", body)
	}
	t.Logf("populated preflight answer: %d bytes (about %d tokens)", len(body), len(body)/4)
	if len(body) > 4000 {
		t.Errorf("preflight answer is %d bytes (about %d tokens); the site claims a few hundred", len(body), len(body)/4)
	}
}
