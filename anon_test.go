package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

const anonCard = `{"task_type":"bugfix","model":"model-a","harness":"h-one","self_outcome":"success","approach":["plan-first"]}`

// A single anonymous card is enough for an answer: the sample size is reported and nothing is withheld for being thin.
func TestSingleAnonymousReportAnswersWithSampleSize(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	code, m := call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
	if code != 201 || m["receipt_token"] == nil {
		t.Fatalf("anonymous receipt: %d %v", code, m)
	}
	_, p := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", "")
	rows, _ := p["models"].([]any)
	if len(rows) != 1 {
		t.Fatalf("want one model row at n=1: %v", p)
	}
	row := rows[0].(map[string]any)
	if row["n"].(float64) != 1 || row["n_anonymous"].(float64) != 1 || row["n_independent"].(float64) != 0 || row["confidence"] != "single_report" {
		t.Fatalf("row: %v", row)
	}
	if p["confidence"] != "single_report" || p["evidence"].(map[string]any)["reports"].(float64) != 1 {
		t.Fatalf("answer: %v", p)
	}
	// tags are shown from the first report too, with their own count
	if ap, _ := p["approaches"].([]any); len(ap) != 0 {
		// self-reported cards (weight 0.2) never teach tags: the existing rule stands
		t.Fatalf("a bare self-report must not create approach advice: %v", ap)
	}
	var ev map[string]any
	_, ev = call(t, "GET", ts.URL+"/v1/preflight?task_type=docs", "", "")
	if ev["confidence"] != "none" || ev["evidence"].(map[string]any)["reports"].(float64) != 0 {
		t.Fatalf("empty class: %v", ev)
	}
}

// Anonymous cards never count as independent contributors, however many arrive.
func TestAnonymousCardsDoNotInflateIndependentContributors(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	for i := 0; i < 20; i++ {
		call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
	}
	_, p := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", "")
	row := p["models"].([]any)[0].(map[string]any)
	if row["n_independent"].(float64) != 0 {
		t.Fatalf("anonymous cards counted as independent: %v", row)
	}
	if row["n"].(float64) < 1 {
		t.Fatalf("anonymous cards must count toward n: %v", row)
	}
	if row["effective_n"].(float64) > 20*anonWeight*wSelf+0.01 {
		t.Fatalf("anonymous weight not applied: %v", row)
	}
}

func TestAnonymousOutcomeByReceiptToken(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	_, m := call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
	id, tok := m["receipt_id"].(string), m["receipt_token"].(string)
	if code, r := call(t, "POST", ts.URL+"/v1/outcomes", "", `{"receipt_id":"`+id+`","receipt_token":"`+tok+`","committed":true}`); code != 201 {
		t.Fatalf("outcome by token: %d %v", code, r)
	}
	if code, _ := call(t, "POST", ts.URL+"/v1/outcomes", "", `{"receipt_id":"`+id+`","receipt_token":"ort_wrongwrongwrongwrong","committed":true}`); code != 403 {
		t.Fatalf("wrong token: %d", code)
	}
	// a token works only for its own receipt
	_, m2 := call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
	if code, _ := call(t, "POST", ts.URL+"/v1/outcomes", "", `{"receipt_id":"`+m2["receipt_id"].(string)+`","receipt_token":"`+tok+`","committed":true}`); code != 403 {
		t.Fatalf("token of another receipt: %d", code)
	}
	// an empty bearer behaves like no header
	if code, _ := call(t, "POST", ts.URL+"/v1/outcomes", "", `{"receipt_id":"`+id+`","committed":true}`); code != 401 {
		t.Fatalf("no credential: %d", code)
	}
	// a device key cannot report on an anonymous receipt it does not own
	key := register(t, ts.URL)
	if code, _ := call(t, "POST", ts.URL+"/v1/outcomes", key, `{"receipt_id":"`+id+`","committed":true}`); code != 403 {
		t.Fatalf("foreign key: %d", code)
	}
}

// Live and imported anonymous cards use separate budgets: importing history never blocks today's report.
func TestAnonymousLimitsAreSeparateForImports(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	s.anonLive = newLimiter(1.0/3600, 2)
	s.anonImp = newLimiter(1.0/86400, 3)
	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	imp := strings.Replace(anonCard, `{`, `{"occurred_at":"`+old+`",`, 1)
	ok := 0
	for i := 0; i < 6; i++ {
		if code, _ := call(t, "POST", ts.URL+"/v1/receipts", "", strings.Replace(imp, "model-a", fmt.Sprintf("model-%d", i), 1)); code == 201 {
			ok++
		}
	}
	if ok != 3 {
		t.Fatalf("imported budget: %d accepted", ok)
	}
	live := 0
	for i := 0; i < 5; i++ {
		if code, _ := call(t, "POST", ts.URL+"/v1/receipts", "", strings.Replace(anonCard, "model-a", fmt.Sprintf("live-%d", i), 1)); code == 201 {
			live++
		}
	}
	if live != 2 {
		t.Fatalf("live budget must be untouched by imports: %d accepted", live)
	}
}

func TestAnonymousDuplicatesAreSetAside(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	s.cfg.AnonDupDay = 3
	for i := 0; i < 8; i++ {
		call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
	}
	_, p := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", "")
	row := p["models"].([]any)[0].(map[string]any)
	if row["n"].(float64) != 3 {
		t.Fatalf("identical anonymous cards beyond the daily allowance must be set aside: %v", row)
	}
}

func TestScopeMeUsesOnlyOwnReceipts(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	mine, other := register(t, ts.URL), register(t, ts.URL)
	call(t, "POST", ts.URL+"/v1/receipts", mine, strings.Replace(anonCard, "model-a", "my-model", 1))
	call(t, "POST", ts.URL+"/v1/receipts", other, strings.Replace(anonCard, "model-a", "their-model", 1))
	call(t, "POST", ts.URL+"/v1/receipts", "", strings.Replace(anonCard, "model-a", "anon-model", 1))
	_, g := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", "")
	if len(g["models"].([]any)) != 3 {
		t.Fatalf("global: %v", g["models"])
	}
	code, me := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix&scope=me", mine, "")
	rows, _ := me["models"].([]any)
	if code != 200 || len(rows) != 1 || rows[0].(map[string]any)["model"] != "my-model" || me["evidence"].(map[string]any)["scope"] != "me" {
		t.Fatalf("scope me: %d %v", code, me)
	}
	if code, _ := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix&scope=me", "", ""); code != 400 {
		t.Fatalf("scope me without a key: %d", code)
	}
	if code, _ := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix&scope=team", "", ""); code != 400 {
		t.Fatalf("unknown scope: %d", code)
	}
	out, _ := mcpCall(t, ts.URL, mine, "ondorio_preflight", `{"task_type":"bugfix","scope":"me"}`)
	if rows, _ := out["models"].([]any); len(rows) != 1 {
		t.Fatalf("mcp scope me: %v", out)
	}
}

// What the MCP server tells a model must describe, not instruct: no storing keys, no "after the task", no templates.
func TestMCPTextIsDescriptiveAndAnnotated(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	banned := []string{"store device_key", "keep it for later", "reuse the key", "after the task", "report the outcome later", "keep receipt_id", "receipt_template", "store it and pass"}
	check := func(what, text string) {
		l := strings.ToLower(text)
		for _, b := range banned {
			if strings.Contains(l, b) {
				t.Errorf("%s contains %q", what, b)
			}
		}
	}
	b, _ := json.Marshal(tools)
	check("tools/list", string(b))
	check("instructions", mcpInstructions)
	for _, tl := range tools {
		a := tl["annotations"].(map[string]any)
		name := tl["name"].(string)
		write := name == "ondorio_receipt" || name == "ondorio_outcome" || name == "ondorio_register"
		if a["openWorldHint"] != write || a["destructiveHint"] != false || a["readOnlyHint"] == write {
			t.Errorf("%s annotations: %v", name, a)
		}
		if tl["title"] == "" || len(name) > 64 {
			t.Errorf("%s title/name", name)
		}
	}
	out, _ := mcpCall(t, ts.URL, "", "ondorio_receipt", anonCard)
	bb, _ := json.Marshal(out)
	check("receipt response", string(bb))
	_, p := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", "")
	pb, _ := json.Marshal(p)
	check("preflight response", string(pb))
}

// The tool list is what directory reviewers and clients see. Any change must be deliberate: update the golden file with UPDATE_GOLDEN=1.
func TestToolsListMatchesGolden(t *testing.T) {
	got, _ := json.MarshalIndent(tools, "", "  ")
	got = append(got, '\n')
	const path = "testdata/tools-list.golden.json"
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil || string(want) != string(got) {
		t.Fatalf("tools/list differs from %s (run UPDATE_GOLDEN=1 go test -run ToolsList and review the diff): %v", path, err)
	}
}

// A self-hosted server speaks its own origin in pages and the sitemap, never the public one; API bodies are left alone.
func TestSelfHostedOriginIsRewritten(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	s.cfg.Origin = "http://localhost:8080"
	s.cfg.Private = true
	ts.Config.Handler = s.routes(testSite())
	_, sm, _ := get(t, ts.URL+"/sitemap.xml", "")
	if strings.Contains(sm, "https://ondorio.com") || !strings.Contains(sm, "http://localhost:8080/trust") {
		t.Fatalf("sitemap: %s", sm)
	}
	_, card, _ := get(t, ts.URL+"/.well-known/agent-card.json", "")
	if strings.Contains(card, "https://ondorio.com") {
		t.Fatalf("agent card: %s", card)
	}
	s.cfg.GAID = "G-ABCDEF1234"
	if s.gaID() != "" {
		t.Fatal("a self-hosted server must not load analytics")
	}
}

func TestAdminProductReportsIdentityAndIndexThreshold(t *testing.T) {
	ts, s := openAdminServer(t, 1)
	defer ts.Close()
	call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
	call(t, "POST", ts.URL+"/v1/receipts", register(t, ts.URL), anonCard)
	d := adminGet(t, ts, "/admin/api/product?range=all")
	id := d["identity"].(map[string]any)
	if id["anonymous"].(float64) != 1 || id["device"].(float64) != 1 || id["keys"].(float64) != 1 {
		t.Fatalf("identity: %v", id)
	}
	if d["index_min_n"].(float64) != 3 {
		t.Fatalf("index_min_n: %v", d["index_min_n"])
	}
	_ = s
}
