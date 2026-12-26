package main

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Optional fields a client may add to a card or an outcome. They are stored (or, where noted, only counted or echoed), none of them
// scores anything, and none is shown to other users as sent. A bad value is left out and listed in dropped_tags: it never costs the card.
// Each is kept as raw JSON until checked, so even a value of the wrong type cannot reject the request.

type CardExtras struct {
	ClientVersion      json.RawMessage `json:"client_version,omitempty"`
	SizeSource         json.RawMessage `json:"size_source,omitempty"`
	DurationMissing    json.RawMessage `json:"duration_missing,omitempty"`
	TokensMissing      json.RawMessage `json:"tokens_missing,omitempty"`
	TestEvidence       json.RawMessage `json:"test_evidence,omitempty"`
	TestsTouched       json.RawMessage `json:"tests_touched,omitempty"`
	TestRule           json.RawMessage `json:"test_rule,omitempty"`
	ClassifyConfidence json.RawMessage `json:"classify_confidence,omitempty"`
	ClassifyRunnerUp   json.RawMessage `json:"classify_runner_up,omitempty"`
	ClassifyVersion    json.RawMessage `json:"classify_version,omitempty"`
	LabelSource        json.RawMessage `json:"label_source,omitempty"`
	RepoHashScheme     json.RawMessage `json:"repo_hash_scheme,omitempty"`
	SaltScope          json.RawMessage `json:"salt_scope,omitempty"`
	DerivedSource      json.RawMessage `json:"derived_source,omitempty"`
	PreflightUsed      json.RawMessage `json:"preflight_used,omitempty"`
	AbortReason        json.RawMessage `json:"abort_reason,omitempty"`
	HumanStops         json.RawMessage `json:"human_stops,omitempty"`
	ApprovalsBy        json.RawMessage `json:"approvals_by,omitempty"`
	PermissionScope    json.RawMessage `json:"permission_scope,omitempty"`
	PermissionGranted  json.RawMessage `json:"permission_granted,omitempty"`
	RemainderNamed     json.RawMessage `json:"remainder_named,omitempty"`
	AcceptanceChanged  json.RawMessage `json:"acceptance_changed,omitempty"`
	Replay             json.RawMessage `json:"replay,omitempty"`
	ModelChosenBy      json.RawMessage `json:"model_chosen_by,omitempty"`
	Reference          json.RawMessage `json:"reference,omitempty"`           // echoed in the answer, never stored
	RunID              json.RawMessage `json:"run_id,omitempty"`              // from a preflight answer; used to time and count the task, never stored
	LostSinceLast      json.RawMessage `json:"lost_since_last,omitempty"`     // added to a daily total, not stored with the card
	DeclinedSinceLast  json.RawMessage `json:"declined_since_last,omitempty"` // added to a daily total, not stored with the card
}

// OutcomeStatus says why a check has, or lacks, a result. Stored per receipt and source; it decides nothing.
type OutcomeStatus struct {
	CIStatus            json.RawMessage `json:"ci_status,omitempty"`
	CIReason            json.RawMessage `json:"ci_reason,omitempty"`
	ChecksRequired      json.RawMessage `json:"checks_required,omitempty"`
	Match               json.RawMessage `json:"match,omitempty"`
	MatchShare          json.RawMessage `json:"match_share,omitempty"`
	LinesGone7d         json.RawMessage `json:"lines_gone_7d,omitempty"`
	SurvivalMethod      json.RawMessage `json:"survival_method,omitempty"`
	RepoCommitsInWindow json.RawMessage `json:"repo_commits_in_window,omitempty"`
	ChangedLater        json.RawMessage `json:"changed_later,omitempty"`
	ClosedReason        json.RawMessage `json:"closed_reason,omitempty"`
}

var (
	reClientVersion = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,20}$`)
	reShortVersion  = regexp.MustCompile(`^[0-9A-Za-z._+-]{1,20}$`)
	reDerivedSource = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,40}$`)
	reReference     = regexp.MustCompile(`^[A-Za-z0-9._-]{1,40}$`)
	reRunID         = regexp.MustCompile(`^run_[a-z2-7]{16}$`)
)

// check returns the value to keep, or false when it is not usable.
type check func(json.RawMessage) (any, bool)

func oneOf(vals ...string) check {
	return func(raw json.RawMessage) (any, bool) {
		var s string
		return s, json.Unmarshal(raw, &s) == nil && in(vals, s)
	}
}

func matching(re *regexp.Regexp) check {
	return func(raw json.RawMessage) (any, bool) {
		var s string
		return s, json.Unmarshal(raw, &s) == nil && re.MatchString(s)
	}
}

func intIn(lo, hi int) check {
	return func(raw json.RawMessage) (any, bool) {
		var n int
		return n, json.Unmarshal(raw, &n) == nil && n >= lo && n <= hi
	}
}

func shareValue(raw json.RawMessage) (any, bool) {
	var f float64
	return f, json.Unmarshal(raw, &f) == nil && f >= 0 && f <= 1
}

func boolValue(raw json.RawMessage) (any, bool) {
	var b bool
	return b, json.Unmarshal(raw, &b) == nil
}

func taskTypeValue(raw json.RawMessage) (any, bool) {
	var s string
	ok := json.Unmarshal(raw, &s) == nil && (in(categoriesFor(variantCode), s) || in(categoriesFor(variantGeneral), s))
	return s, ok
}

func pastDate(raw json.RawMessage) (any, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil, false
	}
	t, err := time.Parse("2006-01-02", s)
	return s, err == nil && t.Before(time.Now().Add(24*time.Hour)) && t.Year() >= 2020
}

type extraField struct {
	name string
	raw  *json.RawMessage
	ok   check
}

// keepValid rewrites each field in place with its checked value, or clears it and reports it. Running it twice changes nothing.
func keepValid(fields []extraField, drop func(name, value string)) {
	for _, f := range fields {
		if len(*f.raw) == 0 {
			continue
		}
		if string(*f.raw) == "null" {
			*f.raw = nil
			continue
		}
		v, ok := f.ok(*f.raw)
		if !ok {
			drop(f.name, shown(*f.raw))
			*f.raw = nil
			continue
		}
		*f.raw, _ = json.Marshal(v)
	}
}

// shown is a dropped value as echoed to its own sender.
func shown(raw json.RawMessage) string {
	s := string(raw)
	var str string
	if json.Unmarshal(raw, &str) == nil {
		s = str
	}
	if len(s) > 60 {
		s = strings.ToValidUTF8(s[:60], "")
	}
	return s
}

func (c *Card) extraFields() []extraField {
	x := &c.CardExtras
	missing := oneOf("no_preflight", "too_old", "no_log", "disabled")
	return []extraField{
		{"client_version", &x.ClientVersion, matching(reClientVersion)},
		{"size_source", &x.SizeSource, oneOf("git", "agent")},
		{"duration_missing", &x.DurationMissing, missing},
		{"tokens_missing", &x.TokensMissing, missing},
		{"tokens.cache_write", &c.Tokens.CacheWrite, intIn(0, c.Tokens.In)}, // part of tokens.in, so never more than it
		{"tokens.scope", &c.Tokens.Scope, oneOf("session", "session_subagents", "partial")},
		{"test_evidence", &x.TestEvidence, oneOf("files_present", "none_found", "not_checked")},
		{"tests_touched", &x.TestsTouched, boolValue},
		{"test_rule", &x.TestRule, matching(reShortVersion)},
		{"classify_confidence", &x.ClassifyConfidence, oneOf("high", "medium", "low")},
		{"classify_runner_up", &x.ClassifyRunnerUp, taskTypeValue},
		{"classify_version", &x.ClassifyVersion, matching(reShortVersion)},
		{"label_source", &x.LabelSource, oneOf("classify", "agent")},
		{"repo_hash_scheme", &x.RepoHashScheme, intIn(0, 1000)},
		{"salt_scope", &x.SaltScope, oneOf("device", "team")},
		{"derived_source", &x.DerivedSource, func(raw json.RawMessage) (any, bool) {
			v, ok := matching(reDerivedSource)(raw)
			return v, ok && c.DerivedFrom != "" // names the source of derived_from, so it needs one
		}},
		{"preflight_used", &x.PreflightUsed, boolValue},
		{"abort_reason", &x.AbortReason, oneOf("user_stopped", "budget", "blocked", "gave_up", "error")},
		{"human_stops", &x.HumanStops, intIn(0, 10000)},
		{"permission_scope", &x.PermissionScope, oneOf("ask", "auto", "full")},
		{"permission_granted", &x.PermissionGranted, pastDate},
		{"remainder_named", &x.RemainderNamed, boolValue},
		{"acceptance_changed", &x.AcceptanceChanged, boolValue},
		{"replay", &x.Replay, oneOf("not_replayed", "replayed_pass", "replayed_fail")},
		{"model_chosen_by", &x.ModelChosenBy, oneOf("user", "agent", "default")},
		{"reference", &x.Reference, matching(reReference)},
		{"run_id", &x.RunID, matching(reRunID)},
		{"lost_since_last", &x.LostSinceLast, intIn(0, 10000)},
		{"declined_since_last", &x.DeclinedSinceLast, intIn(0, 10000)},
	}
}

func (c *Card) validateExtras() {
	keepValid(c.extraFields(), c.drop)
	c.approvalsBy()
}

// approvalsBy keeps the three known kinds of approval; anything else in the object is dropped and named.
func (c *Card) approvalsBy() {
	raw := c.CardExtras.ApprovalsBy
	c.CardExtras.ApprovalsBy = nil
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		c.drop("approvals_by", shown(raw))
		return
	}
	keep := map[string]int{}
	for _, k := range keysOf(m) {
		v, ok := intIn(0, 10000)(m[k])
		if !ok || !in([]string{"permission", "clarification", "correction"}, k) {
			c.drop("approvals_by", shown(json.RawMessage(k)))
			continue
		}
		keep[k] = v.(int)
	}
	if len(keep) > 0 {
		c.CardExtras.ApprovalsBy, _ = json.Marshal(keep)
	}
}

// stored is the JSON kept with a receipt: the checked extras, without those that are only echoed or counted.
func (c *Card) stored() string {
	m := map[string]json.RawMessage{}
	for _, f := range c.extraFields() {
		switch f.name {
		case "reference", "run_id", "lost_since_last", "declined_since_last":
			continue
		}
		if len(*f.raw) > 0 {
			m[strings.Replace(f.name, ".", "_", 1)] = *f.raw
		}
	}
	if len(c.CardExtras.ApprovalsBy) > 0 {
		m["approvals_by"] = c.CardExtras.ApprovalsBy
	}
	if len(m) == 0 {
		return ""
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func rawString(raw json.RawMessage) (s string) {
	json.Unmarshal(raw, &s)
	return s
}

func rawInt(raw json.RawMessage) (n int) {
	json.Unmarshal(raw, &n)
	return n
}

func (o *OutcomeReq) statusFields() []extraField {
	x := &o.OutcomeStatus
	return []extraField{
		{"ci_status", &x.CIStatus, oneOf("passed", "failed", "pending", "no_runs", "cancelled", "unavailable")},
		{"ci_reason", &x.CIReason, oneOf("no_gh", "not_github", "not_authenticated", "required_missing", "window_closed", "other")},
		{"checks_required", &x.ChecksRequired, intIn(0, 10000)},
		{"match", &x.Match, oneOf("exact_commit", "file_overlap", "trailer", "none")},
		{"match_share", &x.MatchShare, shareValue},
		{"lines_gone_7d", &x.LinesGone7d, shareValue},
		{"survival_method", &x.SurvivalMethod, oneOf("blame", "revert_message", "unknown")},
		{"repo_commits_in_window", &x.RepoCommitsInWindow, intIn(0, 10_000_000)},
		{"changed_later", &x.ChangedLater, boolValue},
		{"closed_reason", &x.ClosedReason, oneOf("complete", "window_closed", "discarded", "not_committed")},
	}
}

// hasStatus is true when the report names a status field at all, usable or not.
func (o *OutcomeReq) hasStatus() bool {
	for _, f := range o.statusFields() {
		if len(*f.raw) > 0 && string(*f.raw) != "null" {
			return true
		}
	}
	return false
}

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
