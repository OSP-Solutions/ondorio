package main

import (
	"fmt"
	"net/http"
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

func TestContactAndRegisterHint(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	ts.Config.Handler = s.routes(testSite())
	c := *ts.Client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Get(ts.URL + "/contact")
	if err != nil || resp.StatusCode != 302 || resp.Header.Get("Location") != "/privacy" {
		t.Fatalf("/contact: %v %v", err, resp)
	}
	code, dev := post(t, ts.URL+"/v1/devices", "", "")
	if code != 201 || !strings.Contains(fmt.Sprint(dev), "Send your first receipt") {
		t.Fatalf("register hint missing: %d %v", code, dev)
	}
}
