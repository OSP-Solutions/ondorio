package main

import (
	"strings"
	"testing"
)

func TestStatePage(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	code, body, _ := get(t, ts.URL+"/state", googlebot)
	if code != 200 || !strings.Contains(body, "State of the data") || !strings.Contains(body, "0 receipts from 0 contributors") ||
		!strings.Contains(body, "no task type has results yet") || !strings.Contains(body, `rel="canonical" href="https://ondorio.com/state"`) {
		t.Fatalf("empty state page: %d\n%s", code, body[:min(len(body), 1200)])
	}
	_, sm, _ := get(t, ts.URL+"/sitemap.xml", googlebot)
	if !strings.Contains(sm, "/state") {
		t.Error("state page missing from sitemap")
	}
}
