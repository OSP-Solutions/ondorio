package main

import (
	"encoding/json"
	"strings"
	"testing"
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
