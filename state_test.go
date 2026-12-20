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

// A category can have enough contributors while no single model does. Its page 404s, so the sitemap and /state must not list it.
func TestSitemapAndStateOnlyListRenderablePages(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	for _, m := range []string{"model-a", "model-b", "model-c"} { // 3 independent devices, 3 different models
		post(t, ts.URL+"/v1/receipts", register(t, ts.URL), codeCard("dedupe", "2-3", "20-99", m))
	}
	if ct, _ := s.st.categories(3); len(ct) != 1 {
		t.Fatalf("setup: want the category to count 3 contributors, got %v", ct)
	}
	if tasks, subs := s.publishedCells(); len(tasks)+len(subs) != 0 {
		t.Fatalf("no model has 3 contributors yet, nothing should be published: %v %v", tasks, subs)
	}
	if code, _, _ := get(t, ts.URL+"/code/refactor", googlebot); code != 404 {
		t.Fatalf("page should 404, got %d", code)
	}
	_, sm, _ := get(t, ts.URL+"/sitemap.xml", googlebot)
	if strings.Contains(sm, "/code/refactor") {
		t.Error("sitemap lists a page that 404s")
	}
	_, st, _ := get(t, ts.URL+"/state", googlebot)
	if !strings.Contains(st, "no task type has results yet") {
		t.Errorf("/state should not claim results: %s", st[:min(len(st), 600)])
	}
	for i := 0; i < 2; i++ { // two more devices on model-a: 3 independent contributors for one model
		post(t, ts.URL+"/v1/receipts", register(t, ts.URL), codeCard("dedupe", "2-3", "20-99", "model-a"))
	}
	if code, _, _ := get(t, ts.URL+"/code/refactor", googlebot); code == 200 {
		_, sm, _ = get(t, ts.URL+"/sitemap.xml", googlebot)
		if !strings.Contains(sm, "/code/refactor") {
			t.Error("a page that renders must be in the sitemap")
		}
	}
}
