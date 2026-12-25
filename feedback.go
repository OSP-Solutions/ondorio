package main

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Feedback links give everyday (non-code) work a human signal. Such results depend on someone later saying whether the output was used,
// which an agent rarely learns inside a chat. The receipt response carries a short-lived link the agent can hand to the user; the user
// opens it and gives a thumbs up or down and, optionally, how much they changed by hand.
//
// A link is single-purpose: its token maps to one receipt and can only record accepted / edited for it. It takes no free text, and
// the page returns nothing but fixed wording, so the "no free text comes back" rule holds.

const (
	feedbackTTL  = 7 * 24 * time.Hour
	feedbackUses = 5 // a person may change their mind a few times; no more
)

var reFeedbackTok = regexp.MustCompile(`^fb_[a-z2-7]{20}$`)

// editedShares are the choices offered for "how much of it did you change by hand".
var editedShares = []struct {
	Value float64
	Label string
}{{0, "Not at all"}, {0.25, "A little"}, {0.5, "About half"}, {0.75, "Most of it"}, {1, "Rewrote it"}}

func (s *Server) origin() string {
	if s.cfg.Origin != "" {
		return strings.TrimRight(s.cfg.Origin, "/")
	}
	return "https://ondorio.com"
}

// newFeedbackURL creates a link for a receipt; "" when it could not be stored.
func (s *Server) newFeedbackURL(receiptID string) string {
	tok := "fb_" + rid(12)[:20]
	if err := s.st.createFeedbackLink(hashKey(tok), receiptID, time.Now().Add(feedbackTTL).Unix()); err != nil {
		return ""
	}
	return s.origin() + "/f/" + tok
}

// receiptExtra is the body of a receipt response shared by REST and MCP.
func (s *Server) receiptExtra(id string, c *Card) map[string]any {
	x := map[string]any{"receipt_id": id, "outcome_reporting": "optional; ondorio_outcome (POST /v1/outcomes) accepts observed results for this receipt_id"}
	if c.setAside != "" {
		x["set_aside"] = c.setAside // kept, not counted
	}
	if len(c.droppedTags) > 0 {
		x["dropped_tags"] = c.droppedTags // not in the taxonomy (see /v1/taxonomy); the card was recorded without them
	}
	if len(c.stackNorm) > 0 {
		x["normalized"] = map[string]any{"stack": c.stackNorm}
	}
	if c.Variant == variantGeneral {
		if u := s.newFeedbackURL(id); u != "" {
			x["feedback_url"] = u
			x["feedback_note"] = "Optional link for the person to open within 7 days to rate this output; do not open or submit it yourself. It works only for this receipt and asks for no text."
		}
	}
	return x
}

func (s *Server) feedbackToken(r *http.Request) (hash, receiptID string, code int, msg string) {
	tok := r.PathValue("token")
	if !reFeedbackTok.MatchString(tok) {
		return "", "", 404, "This link is not valid."
	}
	h := hashKey(tok)
	rid, exp, uses, ok := s.st.feedbackLink(h)
	switch {
	case !ok:
		return "", "", 404, "This link is not valid."
	case time.Now().Unix() > exp:
		return "", "", 410, "This link has expired."
	case uses >= feedbackUses:
		return "", "", 410, "This link has been used the maximum number of times."
	}
	return h, rid, 200, ""
}

func feedbackPage(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	// The site-wide policy has form-action 'none', which makes browsers silently drop this page's form submit. This page is the one
	// place that posts a form, back to itself, so allow exactly that.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	w.WriteHeader(code)
	fmt.Fprint(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>Was it useful? - Ondorio</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:30rem;margin:12vh auto;padding:0 1rem;color:#1a1a1a}button{font:inherit;padding:.6rem 1.1rem;margin:.25rem .25rem .25rem 0;border:1px solid #888;border-radius:.5rem;background:#fff;cursor:pointer}fieldset{border:0;padding:0;margin:1rem 0}label{display:block;margin:.2rem 0}small{color:#555}</style></head><body>`+body+`</body></html>`)
}

// hFeedbackGet shows the question. It never records anything: link previews and crawlers fetch with GET.
func (s *Server) hFeedbackGet(w http.ResponseWriter, r *http.Request) {
	_, _, code, msg := s.feedbackToken(r)
	if code != 200 {
		feedbackPage(w, code, "<h1>Link unavailable</h1><p>"+html.EscapeString(msg)+"</p>")
		return
	}
	var b strings.Builder
	b.WriteString(`<h1>Was the AI's answer useful?</h1><p>One tap helps others learn which models work for everyday tasks. No account, no text, nothing about you is stored.</p>
<form method="post"><fieldset><legend>If you used it, how much did you change by hand?</legend>`)
	for _, e := range editedShares { // nothing preselected: an untouched form must not record an answer the person did not give
		fmt.Fprintf(&b, `<label><input type="radio" name="edited" value="%v"> %s</label>`, e.Value, e.Label)
	}
	b.WriteString(`</fieldset><button name="answer" value="up" type="submit">Yes, useful</button><button name="answer" value="down" type="submit">No, not useful</button></form>`)
	feedbackPage(w, 200, b.String())
}

// hFeedbackPost records the answer as a human outcome for the receipt behind the link.
func (s *Server) hFeedbackPost(w http.ResponseWriter, r *http.Request) {
	hash, receiptID, code, msg := s.feedbackToken(r)
	if code != 200 {
		feedbackPage(w, code, "<h1>Link unavailable</h1><p>"+html.EscapeString(msg)+"</p>")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	if err := r.ParseForm(); err != nil {
		feedbackPage(w, 400, "<h1>Could not read that</h1>")
		return
	}
	var o OutcomeReq
	o.ReceiptID, o.Source = receiptID, "human"
	switch r.PostForm.Get("answer") {
	case "up":
		yes := true
		o.Accepted = &yes
		for _, e := range editedShares { // only the offered values are accepted
			if fmt.Sprint(e.Value) == r.PostForm.Get("edited") {
				v := e.Value
				o.Edited = &v
			}
		}
	case "down":
		no := false
		o.Accepted = &no
	default:
		feedbackPage(w, 400, "<h1>Please pick an answer</h1>")
		return
	}
	if err := s.st.insertOutcome(receiptID, time.Now().Unix(), &o); err != nil {
		feedbackPage(w, 500, "<h1>Could not save that</h1><p>Please try again later.</p>")
		return
	}
	s.st.useFeedbackLink(hash)
	feedbackPage(w, 200, "<h1>Thank you</h1><p>Your answer was recorded.</p>")
}

// closestResult names the nearest other kind of work in the same variant that already has a published result, clearly labelled as
// different work, so an empty answer points somewhere. It returns nil when no category has a result.
func (s *Server) closestResult(variant, task string, since int64) map[string]any {
	variant = inferVariant(variant, task)
	tried := 0
	for _, c := range s.st.cellProgress() { // ordered by contributors, most first
		if c.Variant != variant || c.Task == task {
			continue
		}
		if c.Contributors < s.cfg.MinN || tried >= 5 {
			break
		}
		tried++
		rows, err := s.st.rows(filter{variant: variant, task: c.Task, since: since})
		if err != nil {
			continue
		}
		a := aggregate(rows, s.cfg.MinN, variant, s.reputation())
		if len(a.Models) == 0 {
			continue
		}
		top := a.Models[0]
		return map[string]any{
			"variant": variant, "task_type": c.Task, "different_kind_of_work": true,
			"note":      fmt.Sprintf("This is a result for %s work, not the %s work you asked about. Treat it as a rough pointer only.", c.Task, task),
			"top_model": map[string]any{"model": top.Model, "success": top.Success, "ci_lo": top.CILo, "ci_hi": top.CIHi, "n_independent": top.NIndependent},
		}
	}
	return nil
}
