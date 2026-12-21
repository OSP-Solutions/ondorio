package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAdminProductReport(t *testing.T) {
	ts, _ := adminServer(t, "tok")
	defer ts.Close()
	if code, _ := hit(t, "GET", ts.URL+"/admin/api/product", "x", ""); code != 401 {
		t.Fatalf("product report must need the admin session: %d", code)
	}
	key := register(t, ts.URL)
	post(t, ts.URL+"/v1/receipts", key, codeCard("extract-or-split", "2-3", "100-399", "model-a"))
	post(t, ts.URL+"/v1/receipts", key, `{"variant":"normal","task_type":"writing","subtype":"summarize","model":"model-b","harness":"chat","self_outcome":"success","scope":{"input":"10k-50k"},"approach":["sources-provided"]}`)
	c := loginCookie(t, ts.URL, "tok")
	code, body := hit(t, "GET", ts.URL+"/admin/api/product?range=30d", "x", "", c)
	if code != 200 {
		t.Fatalf("product report: %d %s", code, body)
	}
	var d map[string]any
	if err := json.Unmarshal(body, &d); err != nil {
		t.Fatal(err)
	}
	if d["totals"].(map[string]any)["accepted"].(float64) != 2 || len(d["by_class"].([]any)) != 2 || len(d["by_model"].([]any)) != 2 {
		t.Fatalf("unexpected report: %s", body)
	}
	if !strings.Contains(string(body), `"tag":"sources-provided"`) || !strings.Contains(string(body), `"value":"10k-50k"`) {
		t.Fatalf("tags and distributions missing: %s", body)
	}
	_, body = hit(t, "GET", ts.URL+"/admin/api/product?variant=normal", "x", "", c)
	if err := json.Unmarshal(body, &d); err != nil || len(d["by_class"].([]any)) != 1 {
		t.Fatalf("variant filter: %s", body)
	}
}

// The product report carries the same counts for the previous period of equal length, so the admin can show change versus it.
func TestProductReportHasPreviousPeriod(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	dev, _ := s.st.deviceByHash(hashKey(register(t, ts.URL)))
	mk := func(occurred string) *Card {
		c := &Card{}
		if e := strictJSON([]byte(codeCard("dedupe", "2-3", "20-99", "model-a")), c); e != nil {
			t.Fatal(e)
		}
		c.OccurredAt = occurred
		return c
	}
	old := time.Now().Add(-40 * 24 * time.Hour).UTC().Format(time.RFC3339) // inside the 30 days before the last 30
	for _, c := range []*Card{mk(""), mk(old)} {
		if _, e := s.doReceipt(dev, c); e != nil {
			t.Fatal(e)
		}
	}
	rep := s.buildProduct(url.Values{"range": {"30d"}})
	prev, _ := rep["previous"].(map[string]any)
	cur := rep["totals"].(map[string]any)
	if prev == nil || prev["accepted"].(int64) != 1 || cur["accepted"].(int64) != 1 {
		t.Fatalf("previous period: %v / current %v", prev, cur["accepted"])
	}
	if _, has := s.buildProduct(url.Values{"range": {"all"}})["previous"]; has {
		t.Error("'all' has no previous period")
	}
}
