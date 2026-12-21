package main

import (
	"io/fs"
	"strings"
	"testing"
)

// Dynamic pages share the static pages' shell (skip link, header, footer, /site.css); the partials themselves are not public files.
func TestSharedShell(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	site, _ := fs.Sub(siteFS, "site")
	ts.Config.Handler = s.routes(site)
	for _, path := range []string{"/taxonomy", "/state"} {
		code, body, _ := get(t, ts.URL+path, googlebot)
		for _, want := range []string{`href="/site.css"`, `class="skip"`, `<header>`, `<footer>`, `<main id="main">`, `src="/site.js"`} {
			if code != 200 || !strings.Contains(body, want) {
				t.Errorf("%s: want %q (status %d)", path, want, code)
			}
		}
		if strings.Contains(body, "<style") {
			t.Errorf("%s: inline <style> should be gone; styling comes from /site.css", path)
		}
	}
	if code, body, h := get(t, ts.URL+"/site.css", googlebot); code != 200 || !strings.Contains(h.Get("Content-Type"), "text/css") || !strings.Contains(body, "--surface-1") {
		t.Errorf("/site.css: %d %q", code, h.Get("Content-Type"))
	}
	for _, p := range []string{"/_header.html", "/_footer.html"} {
		if code, _, _ := get(t, ts.URL+p, googlebot); code != 404 {
			t.Errorf("%s should not be served, got %d", p, code)
		}
	}
	if csp := s.csp(); !strings.Contains(csp, "style-src 'self'") {
		t.Errorf("csp must allow the shared stylesheet: %s", csp)
	}
}
