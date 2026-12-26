package main

import (
	"testing"
	"time"
)

func TestPartialIsHalfASuccess(t *testing.T) {
	a := aggregate([]recRow{{dev: "d1", indep: "r1", model: "m", self: "partial", ts: time.Now().Unix()}}, 1, variantCode, func(string) (float64, bool) { return 1, true })
	if len(a.Models) != 1 || a.Models[0].Success != 0.5 {
		t.Fatalf("partial: %+v", a.Models)
	}
}

func TestRowSaysWhatItRestsOn(t *testing.T) {
	yes, now := true, time.Now().Unix()
	rows := []recRow{
		{dev: "d1", indep: "r1", model: "m", self: "success", surv: &yes, client: true, ts: now, approach: []string{"plan-first"}},
		{dev: "d2", indep: "r2", model: "m", self: "unknown", imported: true, ts: now, cost: 1},
	}
	a := aggregate(rows, 1, variantCode, func(string) (float64, bool) { return 1, true })
	m := a.Models[0]
	if m.NVerifiedOK != 1 || m.NImported != 1 || m.NUnknown != 1 || m.NProvisional != 1 || m.CostN != 1 || m.DurationN != 0 || m.VerifiedShare != 1 || m.Freshness != "fresh" {
		t.Fatalf("row: %+v", m)
	}
}

func TestEveryRunnerUpWithEnoughReportsMustBeBeaten(t *testing.T) {
	top := ModelRow{Model: "a", N: 50, Success: .95, CILo: .85, CIHi: .99}
	second := ModelRow{Model: "b", N: 50, CILo: .3, CIHi: .5}
	if rec, _ := pickRecommended([]ModelRow{top, second, {Model: "c", N: 3, CILo: .2, CIHi: .95}}, 0, 0); rec != nil {
		t.Fatalf("third model overlaps: %v", rec)
	}
	if rec, _ := pickRecommended([]ModelRow{top, second, {Model: "c", N: 1, CILo: .2, CIHi: 1}}, 0, 0); rec != "a" {
		t.Fatalf("one stray report must not block: %v", rec)
	}
}

func TestResendAndDuplicateNotice(t *testing.T) {
	ts, _ := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	card := codeCard("dedupe", "1", "1-19", "model-a")
	resend := `{"client_id":"0123456789abcdef0123456789abcdef",` + card[1:]
	for _, k := range []string{key, ""} {
		_, first := post(t, ts.URL+"/v1/receipts", k, resend)
		code, again := post(t, ts.URL+"/v1/receipts", k, resend)
		if code != 201 || again["receipt_id"] != first["receipt_id"] {
			t.Fatalf("resend must return the first receipt: %v %v", first, again)
		}
	}
	var last map[string]any
	for i := 0; i < 3; i++ {
		_, last = post(t, ts.URL+"/v1/receipts", register(t, ts.URL), card)
		if last["set_aside"] != nil {
			t.Fatalf("different devices are not duplicates: %v", last)
		}
	}
	k := register(t, ts.URL)
	for i := 0; i < 3; i++ {
		_, last = post(t, ts.URL+"/v1/receipts", k, card)
	}
	if last["set_aside"] != "duplicate" {
		t.Fatalf("third identical card must say so: %v", last)
	}
}

func TestOverlappingPreflightsGiveNoDuration(t *testing.T) {
	_, s := testServer(t, 1)
	s.pre = map[string]int64{"d": time.Now().Unix() - 300}
	key, id, _ := s.register()
	s.pre = map[string]int64{id: time.Now().Unix() - 300}
	s.notePreflight(key)
	if _, ok := s.takePreflight(id); ok {
		t.Fatal("two open tasks on one key must not share a timer")
	}
	s.notePreflight(key)
	s.notePreflight(key) // asking again right away is the same task
	if _, ok := s.takePreflight(id); !ok {
		t.Fatal("a single task keeps its timer")
	}
}

func TestModelRoutePrefixes(t *testing.T) {
	for _, in := range []string{"anthropic/claude-sonnet-5-5", "openrouter/anthropic/claude-sonnet-5.5", "us.anthropic.claude-sonnet-5-5-20260101-v1:0", "anthropic.claude-sonnet-5-5"} {
		if got := canonModel(in); got != "claude-sonnet-5-5" {
			t.Errorf("canonModel(%q)=%q", in, got)
		}
	}
}
