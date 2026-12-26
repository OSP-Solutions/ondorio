package main

import (
	"os"
	"strings"
	"testing"
)

// Every lookup says how much it rests on, including an empty one, and /v1/stats agrees with /state.
func TestDataStatus(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	status := func(q string) map[string]any {
		s.cache = map[string]cacheEnt{}
		_, out := call(t, "GET", ts.URL+"/v1/preflight?"+q, "", "")
		d, ok := out["data_status"].(map[string]any)
		if !ok {
			t.Fatalf("no data_status in %v", out)
		}
		return d
	}
	d := status("task_type=refactor")
	if d["note"] != noteNone || d["reports"] != 0.0 || d["can_compare_models"] != false || d["stage"] != "early" {
		t.Fatalf("empty: %v", d)
	}
	a, b := register(t, ts.URL), register(t, ts.URL)
	card := func(key, model string) {
		post(t, ts.URL+"/v1/receipts", key, codeCard("extract-or-split", "2-3", "100-399", model))
	}
	card(a, "model-a")
	if d = status("task_type=refactor"); d["note"] != noteFew || d["senders"] != 1.0 || d["largest_sender_share"] != 1.0 {
		t.Fatalf("one report: %v", d)
	}
	for _, k := range []string{a, b} {
		card(k, "model-a")
		card(k, "model-b")
	}
	card(a, "model-b")
	d = status("task_type=refactor")
	if d["can_compare_models"] != true || !strings.HasPrefix(d["note"].(string), noteCompare) || !strings.HasSuffix(d["note"].(string), noteOneMost) {
		t.Fatalf("two comparable models, mostly one sender: %v", d)
	}
	_, out := call(t, "GET", ts.URL+"/v1/stats", "", "")
	st := out["stats"].(map[string]any)
	call(t, "POST", ts.URL+"/v1/devices", "", "") // a key that never sends is not a sender
	_, body, _ := get(t, ts.URL+"/state", googlebot)
	if st["keyed_senders"] != 2.0 || !strings.Contains(body, "Senders with a device key: 2 ") {
		t.Fatalf("stats and state disagree: %v", st)
	}
}

// The pages and the server use the same sentence about the data.
func TestEarlyStatementMatchesPages(t *testing.T) {
	gen, err := os.ReadFile("scripts/gen_pages.py")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gen), earlyStatement) {
		t.Error("scripts/gen_pages.py must carry earlyStatement word for word")
	}
}

// A directory's health check is not an agent using the product.
func TestHealthCheckersAreNotAgents(t *testing.T) {
	if _, kind := classifyAgent("mcp-healthcheck/1.0"); kind != "crawler" {
		t.Errorf("health check counted as %q", kind)
	}
	if _, kind := classifyAgent("ondorio-client"); kind != "client" {
		t.Errorf("our client counted as %q", kind)
	}
}

// The north-star measure counts git-checked reports, and recommendations are counted without saying which model.
func TestAdminMeasures(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	_, m := post(t, ts.URL+"/v1/receipts", key, codeCard("extract-or-split", "2-3", "100-399", "model-a"))
	call(t, "POST", ts.URL+"/v1/outcomes", key, `{"receipt_id":"`+m["receipt_id"].(string)+`","source":"client","committed":true}`)
	if w := s.verifiedWeekly(0); len(w) != 1 || w[0]["reports"] != int64(1) || w[0]["keyed_senders"] != int64(1) {
		t.Errorf("verified per week: %v", w)
	}
	s.rec.noteAnswer(map[string]any{"confidence": "low", "recommended": "model-a"})
	s.rec.noteAnswer(map[string]any{"confidence": "none", "recommended": nil})
	s.rec.flush()
	if got := s.answerQuality(window{start: 0, end: 1 << 40}); got[0]["answers"] != int64(1) {
		t.Errorf("answers with a recommendation: %v", got)
	}
}
