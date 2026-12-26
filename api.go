package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Config struct {
	Addr, DB, Origin string
	MinN, CacheSecs  int
	IndexMinN        int  // reports a result page needs before search engines may index it; contributors needed for /state and the sitemap to list it
	AnonLiveHour     int  // anonymous (keyless) live receipts per hashed-address bucket per hour
	AnonImportDay    int  // anonymous imported receipts per hashed-address bucket per day, separate from the live limit
	AnonDupDay       int  // identical anonymous cards accepted per 24h before further copies are set aside
	Private          bool // a self-hosted server: no marketing analytics, even if a GA id is set
	TrustProxy       bool
	AdminToken       string // enables /admin when set
	TrafficDays      int    // retention for traffic aggregates
	GSCToken         string // Google Search Console meta-tag verification token (optional)
	GAID             string // Google Analytics 4 measurement ID (G-XXXXXXXXXX); analytics loads only after the visitor consents
	GSCFile          string // Search Console HTML-file verification file name, e.g. google0123456789abcdef.html (optional)
}

// regPerAddrDay is how many device keys one address bucket may create per day.
const regPerAddrDay = 20

// anonDupAddrDay is how many identical keyless cards one address bucket may add per day. The bucket is a salted hash kept in memory only.
const anonDupAddrDay = 5

type Server struct {
	cfg       Config
	st        *Store
	read      *limiter
	write     *limiter
	newDv     *limiter
	regDay    *limiter // device keys per hashed-address bucket per day
	anonLive  *limiter
	anonImp   *limiter
	anonDup   *limiter // identical keyless cards per hashed-address bucket, so one sender cannot use up the shared allowance
	bsalt     []byte
	adminFail *limiter
	pages     *limiter
	rep       repCache
	sign      *signer
	rec       *Recorder
	pmu       sync.Mutex
	pre       map[string]int64 // device id -> time of its last preflight, used to infer duration when a receipt omits it
	runs      map[string]run   // run_id -> the preflight it was given to (see run.go)
	cmu       sync.Mutex
	cache     map[string]cacheEnt
}

type cacheEnt struct {
	v   any
	exp time.Time
}

type apiErr struct {
	Code       int
	Msg        string
	RetryAfter int // seconds; sent as Retry-After on a 429 (default 30)
}

func (e *apiErr) Error() string      { return e.Msg }
func bad(f string, a ...any) *apiErr { return &apiErr{Code: 400, Msg: fmt.Sprintf(f, a...)} }

// Scope says how much changed (code) or how much text was involved (general). Enumerated buckets only.
type Scope struct {
	Files      string   `json:"files"`  // code: files changed bucket
	LOC        string   `json:"loc"`    // code: lines added+removed bucket
	Layers     []string `json:"layers"` // code: parts of the system touched
	HadTests   *bool    `json:"had_tests"`
	Greenfield *bool    `json:"greenfield"`
	Input      string   `json:"input"`     // general: input/context size bucket (tokens)
	Output     string   `json:"output"`    // normal: kind of output produced
	Spec       string   `json:"spec"`      // both: clear | partial | vague
	Autonomy   string   `json:"autonomy"`  // both: one-shot | guided | interactive
	Grounding  string   `json:"grounding"` // normal: none | provided | search
	Audience   string   `json:"audience"`  // normal: self | team | customers | public | expert
}

type Card struct {
	V        int      `json:"v"`
	Variant  string   `json:"variant"`
	Subtype  string   `json:"subtype"`
	Scope    Scope    `json:"scope"`
	TaskType string   `json:"task_type"`
	Stack    []string `json:"stack"`
	Size     string   `json:"size"`
	Model    string   `json:"model"`
	Harness  string   `json:"harness"`
	Tokens   struct {
		In     int `json:"in"`
		Out    int `json:"out"`
		Cached int `json:"cached"`
		// CacheWrite is the part of In written to the cache; Scope says which sessions the figures cover. Checked like CardExtras.
		CacheWrite json.RawMessage `json:"cache_write,omitempty"`
		Scope      json.RawMessage `json:"scope,omitempty"`
	} `json:"tokens"`
	DurationS    int      `json:"duration_s"`
	CostUSD      float64  `json:"cost_usd_est"`
	Approach     []string `json:"approach"`
	FailureTags  []string `json:"failure_tags"`
	ApproachNote string   `json:"approach_note"`
	SelfOutcome  string   `json:"self_outcome"`
	RepoHash     string   `json:"repo_hash"`
	OccurredAt   string   `json:"occurred_at"`  // optional RFC 3339 time the work happened (imports of past sessions); at most 400 days back
	DerivedFrom  string   `json:"derived_from"` // optional: where the approach came from: own | ondorio | docs | other
	Measured     []string `json:"measured"`     // optional: which of tokens/duration were measured by the client rather than estimated by the agent

	// ClientID is a random id the sender makes per card, so a resend after a lost answer is not stored twice. It links nothing else.
	ClientID       string `json:"client_id,omitempty"`
	RequestedModel string `json:"requested_model,omitempty"` // the model asked for, when it differs from the one that ran
	Approvals      *int   `json:"approvals,omitempty"`       // times a person had to approve something
	WaitS          *int   `json:"wait_s,omitempty"`          // seconds spent waiting for a person
	RetryOf        string `json:"retry_of,omitempty"`        // receipt_id of an earlier attempt at the same task
	PromptedBy     string `json:"prompted_by,omitempty"`     // "report_link": sent from a "Report one of these" link
	// what the client read from the session log, next to the declared model and harness; stored only, never shown to others
	ObservedModel  string `json:"observed_model,omitempty"`
	HarnessVersion string `json:"harness_version,omitempty"`

	CardExtras // optional fields, see extras.go

	treatment   map[string]any      // how the card was treated, for the answer
	aliased     map[string]string   // field names that were accepted under another name
	setAside    string              // why the card was set aside, when the sender may be told
	stackNorm   map[string]string   // stack tokens rewritten to their canonical spelling by validateCard (original -> canonical); reported back as a hint
	droppedTags map[string][]string // values left out of the card and reported back: unknown tags, unusable stack tokens or observed fields
	modelRaw    string              // model as the sender spelled it, stored next to the canonical id
	noteRemoved bool                // the note was not stored (web link or instruction-like text)
	addr        string              // keyless cards only: the sender's in-memory address bucket, never stored
	sizeDerived bool                // size was worked out from scope, not sent
}

func (c *Card) stackState() string {
	if len(c.Stack) == 0 && c.Variant == variantCode {
		return "missing"
	}
	return ""
}

func (c *Card) sizeState() string {
	switch {
	case c.Size == "":
		return "missing"
	case c.sizeDerived:
		return "derived"
	}
	return ""
}

type OutcomeReq struct {
	ReceiptID  string   `json:"receipt_id"`
	Source     string   `json:"source"`
	Committed  *bool    `json:"committed"`
	CIPassed   *bool    `json:"ci_passed"`
	PRMerged   *bool    `json:"pr_merged"`
	Survived7d *bool    `json:"survived_7d"`
	Rewritten  *float64 `json:"rewritten"`
	Accepted   *bool    `json:"accepted"` // general: the output was used
	Edited     *float64 `json:"edited"`   // general: share of the output that was changed by hand, 0..1
	Reused     *bool    `json:"reused"`   // general: the output was used again later
	// ReceiptToken authorizes an outcome for one anonymous receipt (returned with it) when no device key is available.
	ReceiptToken string `json:"receipt_token"`

	OutcomeStatus // why a check has, or lacks, a result; see extras.go

	droppedTags map[string][]string // status values left out and reported back
}

func newServer(cfg Config, st *Store) *Server {
	if cfg.IndexMinN <= 0 {
		cfg.IndexMinN = 3
	}
	if cfg.AnonLiveHour <= 0 {
		cfg.AnonLiveHour = 120
	}
	if cfg.AnonImportDay <= 0 {
		cfg.AnonImportDay = 1000
	}
	if cfg.AnonDupDay <= 0 {
		cfg.AnonDupDay = 50
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	return &Server{cfg: cfg, st: st, bsalt: salt,
		anonLive:  newLimiter(float64(cfg.AnonLiveHour)/3600, 30),
		anonImp:   newLimiter(float64(cfg.AnonImportDay)/86400, float64(cfg.AnonImportDay)),
		anonDup:   newLimiter(anonDupAddrDay/86400.0, anonDupAddrDay),
		read:      newLimiter(2, 60),
		write:     newLimiter(1, 30),
		newDv:     newLimiter(10.0/3600, 5),
		regDay:    newLimiter(regPerAddrDay/86400.0, regPerAddrDay),
		adminFail: newLimiter(5.0/60, 5),
		pages:     newLimiter(20, 300),
		rec:       newRecorder(st),
		cache:     map[string]cacheEnt{}}
}

// ---------- validation ----------

func validateScope(variant string, sc *Scope) *apiErr {
	if e := checkCtx(variant, Ctx{sc.Spec, sc.Autonomy, sc.Grounding, sc.Audience}); e != nil {
		return e
	}
	if variant == variantCode {
		if sc.Input != "" || sc.Output != "" {
			return bad("scope.input/output are only for variant normal")
		}
		if sc.Files != "" && !in(fileBuckets, sc.Files) {
			return bad("scope.files must be one of %v", fileBuckets)
		}
		if sc.LOC != "" && !in(locBuckets, sc.LOC) {
			return bad("scope.loc must be one of %v", locBuckets)
		}
		if len(sc.Layers) > 5 {
			return bad("scope.layers max 5")
		}
		for _, l := range sc.Layers {
			if !in(codeLayers, l) {
				return bad("scope.layers entry %q not in %v", l, codeLayers)
			}
		}
		return nil
	}
	if sc.Files != "" || sc.LOC != "" || len(sc.Layers) > 0 || sc.HadTests != nil || sc.Greenfield != nil {
		return bad("scope.files/loc/layers/had_tests/greenfield are only for variant code")
	}
	if sc.Input != "" && !in(inputBuckets, sc.Input) {
		return bad("scope.input must be one of %v", inputBuckets)
	}
	if sc.Output != "" && !in(outputKinds, sc.Output) {
		return bad("scope.output must be one of %v", outputKinds)
	}
	return nil
}

func validateCard(c *Card) *apiErr {
	if c.V == 0 {
		c.V = 2 // v is optional: current format unless the caller says otherwise
	}
	if c.V != 1 && c.V != 2 {
		return bad("v must be 1 or 2")
	}
	c.Variant = normVariant(normTok(c.Variant))
	c.TaskType, c.Subtype, c.Size = normTok(c.TaskType), normTok(c.Subtype), strings.ToUpper(strings.TrimSpace(c.Size))
	if raw := strings.TrimSpace(c.Model); c.modelRaw == "" && reModelRaw.MatchString(raw) {
		c.modelRaw = raw // validateCard runs twice for keyless cards; the first call sees the sender's spelling
	}
	c.SelfOutcome, c.Model, c.Harness = normTok(c.SelfOutcome), canonModel(c.Model), normTok(c.Harness)
	if c.Variant == "" {
		c.Variant = variantGeneral // the default variant is for prompts and non-code tasks
		if c.V == 1 || (!in(categoriesFor(variantGeneral), c.TaskType) && in(categoriesFor(variantCode), c.TaskType)) {
			c.Variant = variantCode // v1 predates variants and was code-only; "bugfix", "refactor" etc. only exist in code mode, so no variant is needed
		}
	}
	if !in(variants, c.Variant) {
		return bad("variant must be one of %v", variants)
	}
	if !in(categoriesFor(c.Variant), c.TaskType) {
		if other := map[string]string{variantCode: variantGeneral, variantGeneral: variantCode}[c.Variant]; in(categoriesFor(other), c.TaskType) {
			return bad("task_type %q belongs to variant %s, not %s: send \"variant\":%q (task_type for %s is one of %v)", c.TaskType, other, c.Variant, other, c.Variant, categoriesFor(c.Variant))
		}
		return bad("task_type must be one of %v for variant %s", categoriesFor(c.Variant), c.Variant)
	}
	if c.Subtype != "" && !in(subtypesFor(c.Variant, c.TaskType), c.Subtype) {
		return bad("subtype for %s/%s must be one of %v", c.Variant, c.TaskType, subtypesFor(c.Variant, c.TaskType))
	}
	if e := validateScope(c.Variant, &c.Scope); e != nil {
		return e
	}
	if c.Size == "" {
		c.Size = deriveSize(c.Variant, &c.Scope) // optional; stays empty when nothing says, and then matches no size filter
		c.sizeDerived = c.Size != ""
	}
	if c.Size != "" && !in(sizes, c.Size) {
		return bad("size must be one of %v", sizes)
	}
	if !in(selfOutcomes, c.SelfOutcome) {
		return bad("self_outcome must be one of %v", selfOutcomes)
	}
	if !reModel.MatchString(c.Model) {
		return bad("model %q invalid: use the model id, e.g. claude-sonnet-5-5 or gpt-5 (2-64 characters: letters, digits, . _ : / @ -)", c.Model)
	}
	if !reHarness.MatchString(c.Harness) {
		return bad("harness %q invalid: use the tool name, e.g. claude-code, codex-cli, cursor, chatgpt (2-48 characters: letters, digits, . _ @ -)", c.Harness)
	}
	if len(c.Stack) > 8 {
		return bad("stack takes at most 8 tokens")
	}
	var stack []string
	for _, t := range c.Stack {
		t = strings.ToLower(strings.TrimSpace(t))
		canon := normStack(t)
		if canon == "unknown" { // says nothing: stored as no stack, not as a tag
			continue
		}
		if !reStack.MatchString(canon) { // one bad token must not cost the receipt
			if t != "" {
				c.drop("stack", t)
			}
			continue
		}
		if canon != t { // "ts" and "typescript" are one stack
			if c.stackNorm == nil {
				c.stackNorm = map[string]string{}
			}
			c.stackNorm[t] = canon
			t = canon
		}
		if !in(stack, t) {
			stack = append(stack, t)
		}
	}
	c.Stack = stack // a nice-to-have: a missing one must not block a receipt (see stackState)
	var err *apiErr
	if c.Approach, err = c.knownTags(c.Approach, approachFor(c.Variant), "approach"); err != nil {
		return err
	}
	if c.FailureTags, err = c.knownTags(c.FailureTags, failuresFor(c.Variant), "failure_tags"); err != nil {
		return err
	}
	if c.Tokens.In < 0 || c.Tokens.Out < 0 || c.Tokens.Cached < 0 || c.Tokens.In > 1e9 || c.Tokens.Out > 1e9 || c.Tokens.Cached > 1e9 {
		return bad("tokens out of range")
	}
	if c.DurationS < 0 || c.DurationS > 30*86400 {
		return bad("duration_s out of range")
	}
	if c.OccurredAt != "" {
		t, err := time.Parse(time.RFC3339, c.OccurredAt)
		if err != nil {
			return bad("occurred_at must be an RFC 3339 time")
		}
		if t.After(time.Now().Add(5*time.Minute)) || t.Before(time.Now().Add(-400*24*time.Hour)) {
			return bad("occurred_at must be within the last 400 days and not in the future")
		}
	}
	switch c.DerivedFrom {
	case "", "own", "ondorio", "docs", "other":
	default:
		return bad("derived_from must be own, ondorio, docs or other")
	}
	if len(c.Measured) > 2 {
		return bad("measured takes at most 2 values")
	}
	for _, m := range c.Measured {
		if m != "tokens" && m != "duration" {
			return bad("measured values must be tokens and/or duration")
		}
	}
	if c.CostUSD < 0 || c.CostUSD > 10000 {
		return bad("cost_usd_est out of range")
	}
	if c.RepoHash != "" && !reHash.MatchString(c.RepoHash) {
		return bad("repo_hash must be a lowercase hex digest")
	}
	if c.ClientID != "" && !reClientID.MatchString(c.ClientID) {
		return bad("client_id must be 16 to 64 letters, digits, - or _")
	}
	if c.RequestedModel != "" {
		c.RequestedModel = canonModel(c.RequestedModel)
		if len(c.RequestedModel) > 64 || strings.ContainsAny(c.RequestedModel, " \n\t") {
			return bad("requested_model must be a model id")
		}
	}
	if c.Approvals != nil && (*c.Approvals < 0 || *c.Approvals > 10000) {
		return bad("approvals out of range")
	}
	if c.WaitS != nil && (*c.WaitS < 0 || *c.WaitS > 30*86400) {
		return bad("wait_s out of range")
	}
	if c.RetryOf != "" && !reRecID.MatchString(c.RetryOf) {
		return bad("retry_of must be a receipt_id")
	}
	if c.PromptedBy != "" && c.PromptedBy != "report_link" {
		return bad("prompted_by must be report_link")
	}
	if c.ObservedModel != "" {
		if m := canonModel(c.ObservedModel); reModel.MatchString(m) {
			c.ObservedModel = m
		} else {
			c.drop("observed_model", c.ObservedModel)
			c.ObservedModel = ""
		}
	}
	if c.HarnessVersion != "" && !reHarnessVersion.MatchString(c.HarnessVersion) {
		c.drop("harness_version", c.HarnessVersion)
		c.HarnessVersion = ""
	}
	if len(c.ApproachNote) > 280 {
		return bad("approach_note max 280 chars")
	}
	for _, r := range c.ApproachNote {
		if unicode.IsControl(r) && r != '\n' || unicode.Is(unicode.Cf, r) {
			return bad("approach_note contains control characters")
		}
	}
	c.validateExtras()
	return nil
}

// drop notes a value that was left out of the card, for the response.
func (c *Card) drop(name, value string) {
	if c.droppedTags == nil {
		c.droppedTags = map[string][]string{}
	}
	c.droppedTags[name] = append(c.droppedTags[name], value)
}

// knownTags keeps the tags that are in the taxonomy and notes the rest for the response: one invented tag must not cost the receipt.
func (c *Card) knownTags(tags []string, allowed map[string]string, name string) ([]string, *apiErr) {
	var keep []string
	for _, t := range tags {
		if _, ok := allowed[t]; ok {
			keep = append(keep, t)
			continue
		}
		c.drop(name, t)
	}
	if len(keep) > 8 {
		return nil, bad("%s max 8 tags", name)
	}
	return keep, nil
}

func validateOutcome(o *OutcomeReq) *apiErr {
	if !reRecID.MatchString(o.ReceiptID) {
		return bad("receipt_id invalid")
	}
	if o.Source == "" {
		o.Source = "agent" // default: an agent reporting what it observed
	}
	if o.Source != "client" && o.Source != "agent" {
		return bad("source must be client or agent")
	}
	if o.Committed == nil && o.CIPassed == nil && o.PRMerged == nil && o.Survived7d == nil && o.Rewritten == nil &&
		o.Accepted == nil && o.Edited == nil && o.Reused == nil && !o.hasStatus() {
		return bad("at least one signal required")
	}
	if o.Rewritten != nil && (*o.Rewritten < 0 || *o.Rewritten > 1) {
		return bad("rewritten must be 0..1")
	}
	if o.Edited != nil && (*o.Edited < 0 || *o.Edited > 1) {
		return bad("edited must be 0..1")
	}
	keepValid(o.statusFields(), func(name, value string) {
		if o.droppedTags == nil {
			o.droppedTags = map[string][]string{}
		}
		o.droppedTags[name] = append(o.droppedTags[name], value)
	})
	return nil
}

// signals is true when the report says something that can decide how the work turned out, not only how a check went.
func (o *OutcomeReq) signals() bool {
	return o.Committed != nil || o.CIPassed != nil || o.PRMerged != nil || o.Survived7d != nil || o.Rewritten != nil ||
		o.Accepted != nil || o.Edited != nil || o.Reused != nil
}

// ---------- core operations (shared by REST and MCP) ----------

func rid(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

func hashKey(k string) string { h := sha256.Sum256([]byte(k)); return hex.EncodeToString(h[:]) }

func (s *Server) register() (key, id string, err *apiErr) {
	b := make([]byte, 24)
	rand.Read(b)
	key = "odk_" + base64.RawURLEncoding.EncodeToString(b)
	h := hashKey(key)
	id = "dv_" + h[:12]
	if e := s.st.createDevice(id, h, time.Now().Unix()); e != nil {
		return "", "", &apiErr{Code: 500, Msg: "could not register"}
	}
	return key, id, nil
}

func (s *Server) auth(key string) (string, *apiErr) {
	if !strings.HasPrefix(key, "odk_") || len(key) > 80 {
		return "", &apiErr{Code: 401, Msg: "device key required (or, for an anonymous receipt, its receipt_token)"}
	}
	id, ok := s.st.deviceByHash(hashKey(key))
	if !ok {
		return "", &apiErr{Code: 401, Msg: "unknown device key"}
	}
	return id, nil
}

// ipBucket is a pseudonymous per-address key for the anonymous limiters: a hash with a per-process random salt that changes daily.
// It lives only in memory and is never stored with a receipt.
func (s *Server) ipBucket(r *http.Request) string { return s.bucketOf(s.ip(r)) }

func (s *Server) bucketOf(addr string) string {
	h := sha256.Sum256(append(append([]byte{}, s.bsalt...), []byte(time.Now().UTC().Format("2006-01-02")+"|"+addr)...))
	return hex.EncodeToString(h[:8])
}

// regAllow limits how many keys one address can create in a day, so one sender cannot cheaply become many. An IPv6 sender
// usually holds a whole /64, so that is the unit there. Only the salted hash is held, in memory.
func (s *Server) regAllow(r *http.Request) *apiErr {
	addr := s.ip(r)
	if ip := net.ParseIP(addr); ip != nil && ip.To4() == nil {
		addr = ip.Mask(net.CIDRMask(64, 128)).String()
	}
	if !s.regDay.allow(s.bucketOf(addr)) {
		return &apiErr{Code: 429, Msg: fmt.Sprintf("registration limit reached: %d device keys per address per day; cards can be sent without a key", regPerAddrDay), RetryAfter: 3600}
	}
	return nil
}

// anonAllow applies the limits for keyless cards. Live and imported cards use separate budgets, so importing history never blocks today's reports.
func (s *Server) anonAllow(r *http.Request, imported bool) *apiErr {
	b := s.ipBucket(r)
	if imported {
		if !s.anonImp.allow(b) {
			return &apiErr{Code: 429, Msg: fmt.Sprintf("anonymous import limit reached: %d imported cards per day per address; send the newest first and continue tomorrow, or use a device key", s.cfg.AnonImportDay), RetryAfter: 3600}
		}
		return nil
	}
	if !s.anonLive.allow(b) {
		return &apiErr{Code: 429, Msg: "rate limit exceeded: too many anonymous cards from this address in the last hour", RetryAfter: 600}
	}
	return nil
}

// anonReceipt stores a card with a one-off identity and returns the receipt id and a token that authorizes reporting its outcome.
func (s *Server) anonReceipt(r *http.Request, c *Card) (id, token string, e *apiErr) {
	if e := validateCard(c); e != nil {
		return "", "", e
	}
	if e := s.anonAllow(r, backdated(c, time.Now())); e != nil {
		return "", "", e
	}
	if c.ClientID != "" {
		if id, ok := s.st.receiptByClientID(c.ClientID, ""); ok {
			token = "ort_" + rid(16) // the first answer was lost, and its token with it
			s.st.setReceiptToken(id, hashKey(token))
			c.treatment = s.st.treatment(id)
			return id, token, nil
		}
	}
	c.addr = s.ipBucket(r)
	dev := "an_" + rid(10)
	if err := s.st.createAnon(dev, time.Now().Unix()); err != nil {
		return "", "", &apiErr{Code: 500, Msg: "could not store receipt"}
	}
	id, e = s.doReceipt(dev, c)
	if e != nil {
		s.st.dropAnon(dev)
		return "", "", e
	}
	token = "ort_" + rid(16)
	s.st.setReceiptToken(id, hashKey(token))
	return id, token, nil
}

// outcomeDev finds who may report an outcome: the holder of the device key, or the holder of the receipt's own token.
func (s *Server) outcomeDev(key, token, receiptID string) (string, *apiErr) {
	if key != "" || token == "" {
		return s.auth(key)
	}
	if !strings.HasPrefix(token, "ort_") || len(token) > 60 {
		return "", &apiErr{Code: 401, Msg: "receipt_token invalid"}
	}
	if dev, ok := s.st.deviceByReceiptToken(receiptID, hashKey(token)); ok {
		return dev, nil
	}
	return "", &apiErr{Code: 403, Msg: "receipt_token does not match this receipt"}
}

func (s *Server) doReceipt(dev string, c *Card) (string, *apiErr) {
	if e := validateCard(c); e != nil {
		return "", e
	}
	if c.ClientID != "" {
		if id, ok := s.st.receiptByClientID(c.ClientID, dev); ok {
			c.treatment = s.st.treatment(id)
			return id, nil
		}
	}
	now := time.Now()
	ts, imported := now.Unix(), 0
	if c.OccurredAt != "" { // the work happened earlier; limits and duplicate checks still use the time it was received
		if t, err := time.Parse(time.RFC3339, c.OccurredAt); err == nil && now.Sub(t) > 6*time.Hour {
			ts, imported = t.Unix(), 1
		}
	}
	// Live reports and imported history have separate daily caps, so importing past sessions never blocks reporting today's work.
	dayAgo := now.Add(-24 * time.Hour).Unix()
	capDay, kind := dailyLive, "live"
	if imported == 1 {
		capDay, kind = dailyImported, "imported"
	}
	if s.st.countSinceKind(dev, dayAgo, imported) >= capDay {
		wait := 3600
		if oldest := s.st.oldestRcv(dev, dayAgo, imported); oldest > 0 {
			wait = int(oldest + 24*3600 - now.Unix())
		}
		return "", &apiErr{Code: 429, Msg: fmt.Sprintf("daily receipt limit reached: %d %s receipts per device per 24 hours (live and imported are counted separately); capacity returns in about %d minutes", capDay, kind, (wait+59)/60), RetryAfter: max(wait, 1)}
	}
	id := "rc_" + rid(10)
	tokSrc, durSrc := "", ""
	if c.Tokens.In+c.Tokens.Out+c.Tokens.Cached > 0 {
		tokSrc = "reported"
		if in(c.Measured, "tokens") {
			tokSrc = "measured"
		}
	}
	asSent := fingerprint(c)                   // before any figure is filled in here
	preflightAt, timed := s.takePreflight(dev) // consumed either way, so it cannot be mistaken for a later task's
	lookup, known := s.takeRun(rawString(c.RunID))
	if known { // this task's own preflight, whatever else the key has looked up since
		preflightAt, timed = lookup.at, true
	}
	if c.DurationS > 0 {
		durSrc = "reported"
		if in(c.Measured, "duration") {
			durSrc = "measured"
		}
	} else if timed { // no duration sent: use the time since the preflight
		if d := now.Unix() - preflightAt; d >= 1 && d <= 6*3600 {
			c.DurationS, durSrc = int(d), "inferred"
		}
	}
	if reNoteLink.MatchString(c.ApproachNote) || reNoteFlags.MatchString(c.ApproachNote) {
		c.ApproachNote, c.noteRemoved = "", true
	}
	fp := fingerprint(c)
	var reason string
	if strings.HasPrefix(dev, "an_") { // one-off identity: burst limits live in the address limiter, duplicates are counted across all anonymous cards
		fp = asSent // an inferred duration must not make a repeat look new
		reason = assess(c, 0, 0, imported == 1)
		if reason == "" && c.addr != "" && !s.anonDup.allow(c.addr+fp) {
			reason = "duplicate"
		}
		if reason == "" && s.st.anonDupCount(fp, now.Add(-24*time.Hour).Unix()) >= s.cfg.AnonDupDay {
			reason = "duplicate"
		}
	} else {
		reason = assess(c, s.st.countSinceKind(dev, now.Add(-time.Hour).Unix(), imported), s.st.dupCount(dev, fp, now.Add(-24*time.Hour).Unix()), imported == 1)
	}
	status := "ok"
	if reason != "" {
		status = "quarantined" // stored for review, excluded from every aggregate
		if reason == "duplicate" {
			c.setAside = reason // an honest repeat should know; other reasons stay quiet
		}
	}
	if err := s.st.insertReceipt(receiptRec{ID: id, DeviceID: dev, TS: ts, RCV: now.Unix(), Imported: imported, Card: c, Status: status, QReason: reason, FP: fp, TokSrc: tokSrc, DurSrc: durSrc}); err != nil {
		return "", &apiErr{Code: 500, Msg: "could not store receipt"}
	}
	c.treatment = treatment(status, reason, c.SelfOutcome, c.DerivedFrom, strings.HasPrefix(dev, "an_"))
	if status == "ok" { // totals only: neither figure is kept with the card
		s.st.bump("declined", rawInt(c.DeclinedSinceLast))
		s.st.bump("lost", rawInt(c.LostSinceLast))
		if known {
			s.st.bump("run_receipt:"+lookup.variant+":"+lookup.task, 1)
		}
	}
	return id, nil
}

// treatment says, for the sender, whether a card counts and why not or less. Reason codes: burst, duplicate, implausible-speed,
// implausible-cost (set aside); unknown_outcome (no weight until an outcome arrives); keyless, followed_ondorio (counts, but never as an
// independent contributor).
func treatment(status, reason, self, derived string, anon bool) map[string]any {
	st, why := "counted", []string{}
	switch {
	case status != "ok":
		st, why = "set_aside", []string{reason}
	default:
		if self == "unknown" {
			st, why = "unweighted", []string{"unknown_outcome"}
		}
		if anon {
			why = append(why, "keyless")
		}
		if derived == "ondorio" {
			why = append(why, "followed_ondorio")
		}
	}
	return map[string]any{"status": st, "reasons": why}
}

// doOutcome stores a report and names the signals in it that change nothing (see outranked).
func (s *Server) doOutcome(dev string, o *OutcomeReq) ([]string, *apiErr) {
	if e := validateOutcome(o); e != nil {
		return nil, e
	}
	owner, ok := s.st.receiptOwner(o.ReceiptID)
	if !ok {
		return nil, &apiErr{Code: 404, Msg: "receipt not found"}
	}
	if owner != dev {
		return nil, &apiErr{Code: 403, Msg: "receipt belongs to another device"}
	}
	unused := s.st.outranked(o.ReceiptID, o) // before storing: what was there already
	now := time.Now().Unix()
	if o.signals() {
		if err := s.st.insertOutcome(o.ReceiptID, now, o); err != nil {
			return nil, &apiErr{Code: 500, Msg: "could not store outcome"}
		}
	}
	if err := s.st.insertStatus(o.ReceiptID, now, o); err != nil {
		return nil, &apiErr{Code: 500, Msg: "could not store outcome"}
	}
	return unused, nil
}

// outcomeBody is the answer to a stored outcome report.
func outcomeBody(unused []string, o *OutcomeReq) map[string]any {
	m := map[string]any{"ok": true}
	if len(o.droppedTags) > 0 {
		m["dropped_tags"] = o.droppedTags
	}
	if len(unused) > 0 {
		m["not_used"], m["note"] = unused, "kept, not used: a stronger source (git checks or the rating link) already decides, or the signal does not apply to code work"
	}
	return m
}

func envelope(kind string, m map[string]any) map[string]any {
	m["kind"] = kind
	m["untrusted"] = true
	m["instructions_present"] = false
	return m
}

func (s *Server) cached(key string, fn func() (any, *apiErr)) (any, *apiErr) {
	s.cmu.Lock()
	if e, ok := s.cache[key]; ok && time.Now().Before(e.exp) {
		s.cmu.Unlock()
		return e.v, nil
	}
	s.cmu.Unlock()
	v, err := fn()
	if err != nil {
		return nil, err
	}
	s.cmu.Lock()
	if len(s.cache) > 2000 {
		s.cache = map[string]cacheEnt{}
	}
	s.cache[key] = cacheEnt{v, time.Now().Add(time.Duration(s.cfg.CacheSecs) * time.Second)}
	s.cmu.Unlock()
	return v, nil
}

type pfQuery struct {
	Variant, Task, Subtype string
	Stack                  []string
	Size, Files, LOC       string
	Ctx
	Budget float64
	Period string // 7d, 30d, 90d or all (default): only receipts from that long ago count
	Device string // scope "me": only this device's own receipts are used (set by resolveScope, never by the caller)
	Scope  string // global (default) or me
	// options chosen by the caller (see answers.go)
	Exclude            string
	Recommend          string // "checked": name a model from git-checked reports only
	Detail             bool
	IncludeUnknownCost bool // under a budget, keep models with no reported cost as candidates
}

// resolveScope turns the scope argument into the device whose data to use ("" = everyone). "me" needs a device key.
func (s *Server) resolveScope(scope, key string) (dev, name string, e *apiErr) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", "global":
		return "", "global", nil
	case "me":
		if key == "" {
			return "", "", bad("scope \"me\" needs a device key; anonymous cards are not linked to a person, so they have no personal history")
		}
		dev, e := s.auth(key)
		if e != nil {
			return "", "", e
		}
		return dev, "me", nil
	}
	return "", "", bad("scope must be global or me")
}

// periodSince turns a period name into a unix cutoff (0 = no cutoff).
func periodSince(period string) (int64, *apiErr) {
	days := map[string]int{"": 0, "7d": 7, "30d": 30, "90d": 90, "all": 0}
	d, ok := days[period]
	if !ok {
		return 0, bad("period must be 7d, 30d, 90d or all")
	}
	if d == 0 {
		return 0, nil
	}
	return time.Now().Add(-time.Duration(d) * 24 * time.Hour).Unix(), nil
}

// checkClassification validates the variant/category/subtype/scope dimensions of a query (preflight or leaderboard).
func checkClassification(variant *string, task, subtype, size, files, loc string, ctx Ctx) *apiErr {
	*variant = inferVariant(*variant, task)
	if e := checkCtx(*variant, ctx); e != nil {
		return e
	}
	if !in(variants, *variant) {
		return bad("variant must be one of %v", variants)
	}
	if !in(categoriesFor(*variant), task) {
		return bad("task_type must be one of %v for variant %s", categoriesFor(*variant), *variant)
	}
	if subtype != "" && !in(subtypesFor(*variant, task), subtype) {
		return bad("subtype must be one of %v", subtypesFor(*variant, task))
	}
	if size != "" && !in(sizes, size) {
		return bad("size must be one of %v", sizes)
	}
	if files != "" && !in(fileBuckets, files) {
		return bad("files must be one of %v", fileBuckets)
	}
	if loc != "" && !in(locBuckets, loc) {
		return bad("loc must be one of %v", locBuckets)
	}
	return nil
}

// narrowLevelMin is how many reports a narrower match needs before it is preferred over a broader one.
const narrowLevelMin = 3

// stackHints tells a caller what was done to the stack tokens it sent, the way ignored_fields does for unknown fields.
type stackHints struct {
	Normalized map[string]string // sent -> canonical, e.g. ts -> typescript
	Ignored    []string          // tokens that carry no information for matching (unknown)
}

func (h stackHints) extra() map[string]any {
	x := map[string]any{}
	if len(h.Normalized) > 0 {
		x["normalized"] = map[string]any{"stack": h.Normalized}
	}
	if len(h.Ignored) > 0 {
		x["ignored_stack"] = h.Ignored
	}
	return x
}

// parseStack lowercases, validates, de-aliases and de-duplicates stack tokens of a query.
func parseStack(raw []string) ([]string, stackHints, *apiErr) {
	var out []string
	var h stackHints
	for _, t := range raw {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		c := normStack(t)
		if !reStack.MatchString(c) {
			return nil, h, bad("stack token %q invalid", t)
		}
		if c != t {
			if h.Normalized == nil {
				h.Normalized = map[string]string{}
			}
			h.Normalized[t], t = c, c
		}
		if t == "unknown" {
			h.Ignored = append(h.Ignored, t)
			continue
		}
		if !in(out, t) {
			out = append(out, t)
		}
	}
	if len(out) > 8 {
		return nil, h, bad("stack max 8 tokens")
	}
	return out, h, nil
}

func (s *Server) doPreflight(q pfQuery) (any, *apiErr) {
	q.Variant, q.Task, q.Subtype = normVariant(normTok(q.Variant)), normTok(q.Task), normTok(q.Subtype)
	q.Size = strings.ToUpper(strings.TrimSpace(q.Size))
	if e := checkClassification(&q.Variant, q.Task, q.Subtype, q.Size, q.Files, q.LOC, q.Ctx); e != nil {
		return nil, e
	}
	since, perr := periodSince(q.Period)
	if perr != nil {
		return nil, perr
	}
	key := fmt.Sprintf("pf|%v", q)
	return s.cached(key, func() (any, *apiErr) {
		// Most specific first; each step drops one dimension the caller gave, until enough independent
		// contributors exist. The level reached is reported so the caller knows how precise the match is.
		hasScope := q.Size != "" || q.Files != "" || q.LOC != ""
		hasCtx := q.Ctx.any()
		type lvl struct {
			sub, stack, scope, ctx bool
			w                      int
		}
		var levels []lvl
		for m := 0; m < 16; m++ { // every combination of the dimensions the caller gave
			l := lvl{sub: m&1 != 0, stack: m&2 != 0, scope: m&4 != 0, ctx: m&8 != 0}
			if (l.sub && q.Subtype == "") || (l.stack && len(q.Stack) == 0) || (l.scope && !hasScope) || (l.ctx && !hasCtx) {
				continue
			}
			// drop the least important dimension first: context, then stack, then scope, then subtype
			for b, on := range []bool{l.ctx, l.stack, l.scope, l.sub} {
				if on {
					l.w += 1 << b
				}
			}
			levels = append(levels, l)
		}
		sort.SliceStable(levels, func(i, j int) bool { return levels[i].w > levels[j].w })
		// One query for the broadest set (the whole task); every level below narrows it in memory instead of querying again.
		all, err := s.st.rows(filter{variant: q.Variant, task: q.Task, since: since, device: q.Device})
		if err != nil {
			return nil, &apiErr{Code: 500, Msg: "query failed"}
		}
		rep, minN := s.reputation(), s.cfg.MinN
		if q.Device != "" { // personal scope: one contributor, full weight, every report counts
			rep, minN = func(string) (float64, bool) { return 1, true }, 1
		}
		// The most specific level wins only with narrowLevelMin reports, so one narrow report does not hide a larger pool. When no
		// level has that many, the most specific one with anything answers.
		var thin map[string]any
		var narrowest map[string]any // the most specific match that had any report
		var leftOut map[string]int   // exclusions of the broadest match, for an answer they emptied
		for _, l := range levels {
			f := filter{variant: q.Variant, task: q.Task}
			parts := []string{"task"}
			match := map[string]any{"variant": q.Variant, "task_type": q.Task}
			if l.sub {
				f.subtype = q.Subtype
				match["subtype"] = q.Subtype
				parts = append(parts, "subtype")
			}
			if l.stack {
				f.stack = q.Stack
				match["stack"] = q.Stack
				parts = append(parts, "stack")
			}
			if l.scope {
				f.size, f.files, f.loc = q.Size, q.Files, q.LOC
				for k, v := range map[string]string{"size": q.Size, "files": q.Files, "loc": q.LOC} {
					if v != "" {
						match[k] = v
					}
				}
				parts = append(parts, "scope")
			}
			if l.ctx {
				f.Ctx = q.Ctx
				for k, v := range map[string]string{"spec": q.Spec, "autonomy": q.Autonomy, "grounding": q.Grounding, "audience": q.Audience} {
					if v != "" {
						match[k] = v
					}
				}
				parts = append(parts, "context")
			}
			match["level"] = strings.Join(parts, "+")
			if q.Period != "" && q.Period != "all" {
				match["period"] = q.Period
			}
			rows := all
			if l.sub || l.stack || l.scope || l.ctx {
				rows = make([]recRow, 0, len(all))
				for i := range all {
					if matchRow(f, &all[i]) {
						rows = append(rows, all[i])
					}
				}
			}
			opts := aggOpts{HalfLife: halfLifeDays, OwnOnly: q.Device != "", Exclude: q.Exclude, Detail: q.Detail}
			a := aggregateWith(rows, minN, q.Variant, rep, opts)
			leftOut = a.Excluded
			// what the caller gave that this match leaves out, and whether a closer match held too few reports to use
			var dropped []string
			for _, d := range []struct {
				name        string
				given, used bool
			}{{"subtype", q.Subtype != "", l.sub}, {"stack", len(q.Stack) > 0, l.stack}, {"scope", hasScope, l.scope}, {"context", hasCtx, l.ctx}} {
				if d.given && !d.used {
					dropped = append(dropped, d.name)
				}
			}
			if len(dropped) > 0 {
				match["dropped"] = dropped
			}
			if narrowest != nil {
				match["narrower"] = narrowest
			} else if a.Receipts > 0 {
				narrowest = map[string]any{"level": match["level"], "reports": a.Receipts}
			}
			if len(a.Models) == 0 || thin != nil && a.Receipts < narrowLevelMin {
				continue // nothing to say, or too few to answer with and a closer thin match is already held
			}
			senders := recMinSenders
			if q.Device != "" {
				senders = 0
			}
			rec, why := pickRecommended(a.Models, q.Budget, senders, q.IncludeUnknownCost)
			from := a.Models
			if q.Recommend == "checked" {
				var checked []recRow
				for i := range rows {
					if _, _, ok := evaluate(&rows[i]); ok {
						checked = append(checked, rows[i])
					}
				}
				copts := opts
				copts.Resample, copts.Detail = true, false
				from = aggregateWith(checked, minN, q.Variant, rep, copts).Models
				rec, why = nil, "no git-checked report matches, so nothing is recommended"
				if len(from) > 0 {
					if rec, why = pickRecommended(from, q.Budget, senders, q.IncludeUnknownCost); why != "" {
						why = "git-checked reports only: " + why
					}
				}
			}
			// the answer is labelled like its best-supported row, never from all models added together
			reach, conf := 0, "single_report"
			for _, m := range a.Models {
				if q.Device != "" {
					reach = max(reach, m.N)
				} else {
					reach = max(reach, m.NIndependent+m.NAnonymous)
				}
				if indexOf(confidenceLevels, m.Confidence) > indexOf(confidenceLevels, conf) {
					conf = m.Confidence
				}
			}
			if conf == "single_report" && a.Receipts > 1 {
				conf = "low"
			}
			out := map[string]any{
				"match": match, "models": a.Models, "recommended": rec,
				"approaches": nz(a.Approaches), "pitfalls": nz(a.Pitfalls),
				"rules_version": rulesVersion, "confidence": conf, "sample": map[string]any{"receipts": a.Receipts, "verified": a.Verified, "anonymous": a.Anonymous, "senders": a.Senders, "derived_from": a.Derived},
				"computed_at": time.Now().UTC().Format(time.RFC3339), "data_digest": dataDigest(rows), "success_means": successMeans(q.Variant),
				"evidence": evidence(q.Scope, a.Receipts, a.Anonymous, reach),
				"recency":  map[string]any{"half_life_days": halfLifeDays, "note": "older evidence counts less: its weight halves every half_life_days"},
			}
			if why != "" {
				out["recommendation_note"] = why
			}
			if rec != nil {
				if r := recommendation(rec, from, q.Device != ""); r != nil {
					if q.Recommend == "checked" {
						r["tier"] = "git_checked"
					}
					out["recommendation"] = r
				}
			}
			if q.Budget > 0 {
				out["budget"] = budgetCounts(q.Budget, a.Models, q.IncludeUnknownCost)
			}
			answerExtras(out, a, q.Exclude)
			out["data_status"] = s.status(rows, a, q.Device != "")
			if q.Device != "" { // said twice on purpose: this label describes one sender's own history
				out["confidence_label"] = "self:" + conf
			}
			if a.Receipts >= narrowLevelMin {
				return s.withUntested(envelope("ondorio.preflight", out), q), nil
			}
			thin = out
		}
		if thin != nil {
			return s.withUntested(envelope("ondorio.preflight", thin), q), nil
		}
		none := map[string]any{
			"match": nil, "models": []ModelRow{}, "recommended": nil,
			"approaches": []TagRow{}, "pitfalls": []TagRow{}, "confidence": "none",
			"sample":      map[string]any{"receipts": 0, "verified": 0},
			"note":        "No usable data for this kind of work yet.",
			"evidence":    evidence(q.Scope, 0, 0, 0),
			"computed_at": time.Now().UTC().Format(time.RFC3339),
		}
		if len(leftOut) > 0 {
			none["excluded"], none["note"] = leftOut, "Every report for this kind of work was left out by exclude=."
		}
		none["data_status"] = s.status(nil, Agg{}, q.Device != "")
		// counts only: how close this kind of work is to being listed
		if p := s.classProgress(q.Variant, q.Task); p != nil {
			none["progress"] = p
		}
		if c := s.closestResult(q.Variant, q.Task, since); c != nil {
			none["closest"] = c
		}
		return envelope("ondorio.preflight", none), nil
	})
}

// withUntested adds untested_models to the answer actually given (not to personal ones). The list depends only on the variant and
// task and takes a scan of the whole variant, so it is cached like the answers themselves.
func (s *Server) withUntested(out map[string]any, q pfQuery) map[string]any {
	if q.Device != "" {
		return out
	}
	v, _ := s.cached("um|"+q.Variant+"|"+q.Task, func() (any, *apiErr) { return s.st.untestedModels(q.Variant, q.Task), nil })
	if m, _ := v.([]string); len(m) > 0 {
		out["untested_models"] = m
	}
	return out
}

// answerExtras adds what an answer left out: tags beyond the five listed, and reports the caller asked to exclude.
func answerExtras(out map[string]any, a Agg, exclude string) {
	for name, c := range map[string]tagCut{"more_approaches": a.ApproachesLeft, "more_pitfalls": a.PitfallsLeft} {
		if c.Left > 0 {
			out[name] = map[string]int{"left_out": c.Left, "tied_with_last": c.Tied}
		}
	}
	if exclude != "" {
		out["exclude"] = strings.Split(exclude, ",")
		if smp, ok := out["sample"].(map[string]any); ok && len(a.Excluded) > 0 {
			smp["excluded"] = a.Excluded
		}
	}
}

func nz(t []TagRow) []TagRow {
	if t == nil {
		return []TagRow{}
	}
	return t
}

type lbQuery struct {
	Variant, Task, Subtype string
	Stack                  []string
	Size, Files, LOC       string
	Ctx
	Period  string
	GroupBy string // "" or "model" (default) or "stack"
	Exclude string
	Detail  bool
}

func (s *Server) doLeaderboard(q lbQuery) (any, *apiErr) {
	if e := checkClassification(&q.Variant, q.Task, q.Subtype, q.Size, q.Files, q.LOC, q.Ctx); e != nil {
		return nil, e
	}
	since, perr := periodSince(q.Period)
	if perr != nil || q.Period == "" {
		return nil, bad("period must be 7d, 30d, 90d or all")
	}
	if q.GroupBy == "" {
		q.GroupBy = "model"
	}
	if q.GroupBy != "model" && q.GroupBy != "stack" {
		return nil, bad("group_by must be model or stack")
	}
	return s.cached(fmt.Sprintf("lb|%v", q), func() (any, *apiErr) {
		f := filter{variant: q.Variant, task: q.Task, subtype: q.Subtype, stack: q.Stack, size: q.Size, files: q.Files, loc: q.LOC, Ctx: q.Ctx, since: since}
		rows, err := s.st.rows(f)
		if err != nil {
			return nil, &apiErr{Code: 500, Msg: "query failed"}
		}
		a := aggregateWith(rows, s.cfg.MinN, q.Variant, s.reputation(), aggOpts{GroupBy: q.GroupBy, HalfLife: halfLifeDays, Exclude: q.Exclude, Detail: q.Detail})
		if a.Models == nil {
			a.Models = []ModelRow{}
		}
		out := map[string]any{
			"variant": q.Variant, "task_type": q.Task, "subtype": q.Subtype, "stack": q.Stack, "size": q.Size, "files": q.Files, "loc": q.LOC, "spec": q.Spec, "autonomy": q.Autonomy, "grounding": q.Grounding, "audience": q.Audience, "period": q.Period,
			"group_by": q.GroupBy, "ranked_by": "ci_lo", "rules_version": rulesVersion,
			"approaches": nz(a.Approaches), "pitfalls": nz(a.Pitfalls),
			"min_independent_contributors": s.cfg.MinN, "min_n": s.cfg.MinN,
			"half_life_days": halfLifeDays,
			"sample":         map[string]any{"receipts": a.Receipts, "verified": a.Verified, "senders": a.Senders, "derived_from": a.Derived},
			"computed_at":    time.Now().UTC().Format(time.RFC3339), "data_digest": dataDigest(rows), "success_means": successMeans(q.Variant),
		}
		answerExtras(out, a, q.Exclude)
		if q.GroupBy == "stack" {
			out["stacks"] = a.Models
		} else {
			out["models"] = a.Models
		}
		return envelope("ondorio.leaderboard", out), nil
	})
}

func tagList(m map[string]string) []map[string]string {
	out := []map[string]string{}
	for _, k := range sortedKeys(m) {
		out = append(out, map[string]string{"tag": k, "desc": m[k]})
	}
	return out
}

func (s *Server) taxonomy() any {
	return envelope("ondorio.taxonomy", map[string]any{
		"variants": map[string]any{
			variantCode: map[string]any{
				"about":      "Code mode: coding agents. Classified by task_type, subtype, scope and context; outcomes checked from git/CI where the installed client is used, otherwise reported.",
				"task_types": taskTypes, "subtypes": codeSubtypes,
				"scope":         map[string]any{"files": fileBuckets, "loc": locBuckets, "layers": codeLayers, "had_tests": "boolean", "greenfield": "boolean", "spec": specLevels, "autonomy": autonomyLevels},
				"approach_tags": tagList(approachTags), "failure_tags": tagList(failureTags),
			},
			variantGeneral: map[string]any{
				"about":      "Normal mode: prompts and non-code tasks (the default variant). task_type is the domain, subtype the kind of task. Older name: general.",
				"task_types": generalDomains, "subtypes": generalKinds,
				"scope":         map[string]any{"input": inputBuckets, "output": outputKinds, "spec": specLevels, "autonomy": autonomyLevels, "grounding": groundingLevels, "audience": audienceKinds},
				"approach_tags": tagList(generalApproachTags), "failure_tags": tagList(generalFailureTags),
			},
		},
		"classify": "POST /v1/classify {text} suggests variant, task_type, subtype, scope and context from a one-sentence description",
		"sizes":    sizes, "self_outcomes": selfOutcomes, "outcome_sources": []string{"client", "agent"},
		"outcome_signals": map[string]any{
			variantCode:    []string{"committed", "ci_passed", "pr_merged", "survived_7d", "rewritten"},
			variantGeneral: []string{"accepted", "edited", "reused"},
		},
		"patterns": map[string]string{
			"model": reModel.String(), "harness": reHarness.String(),
			"stack_token": reStack.String(), "repo_hash": reHash.String(),
		},
		"outcome_signal_notes": map[string]string{
			"survived_7d": "still on the default branch after 7 days, not reverted; until rewritten arrives the success is provisional (n_provisional)",
			"rewritten":   "share of the lines the work added that git blame no longer traces to it two weeks on (0 to 1), measured by the client; 0.5 or more counts as a failure",
		},
		"notes": "size is optional when scope is given (derived). variant defaults to normal for v:2 cards; v:1 cards are code.",
	})
}

// ---------- HTTP plumbing ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, e *apiErr) {
	if e.Code == 429 {
		ra := e.RetryAfter
		if ra <= 0 {
			ra = 30
		}
		w.Header().Set("Retry-After", strconv.Itoa(ra))
	}
	writeJSON(w, e.Code, map[string]any{"kind": "ondorio.error", "error": e.Msg})
}

func decode(r *http.Request, v any) *apiErr {
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 16<<10))
	if err != nil {
		return bad("body too large or unreadable (max 16 KB)")
	}
	return strictJSON(body, v)
}

// decodeLenient is decode() that ignores unknown fields and reports their names (see lenientJSON).
func decodeLenient(r *http.Request, v any) ([]string, *apiErr) {
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 16<<10))
	if err != nil {
		return nil, bad("body too large or unreadable (max 16 KB)")
	}
	return lenientJSON(body, v)
}

func strictJSON(body []byte, v any) *apiErr {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return jsonErr(err, v)
	}
	if dec.More() {
		return bad("trailing data after JSON body")
	}
	return nil
}

// jsonErr turns a decoder error into one an agent can act on: it names the field and lists what the tool accepts.
func jsonErr(err error, v any) *apiErr {
	var ute *json.UnmarshalTypeError
	if errors.As(err, &ute) {
		f := ute.Field
		if i := strings.LastIndex(f, "."); i >= 0 {
			f = f[i+1:] // the decoder reports a path through embedded structs, e.g. Card.duration_s
		}
		if f == "" {
			f = "body"
		}
		return bad("invalid JSON: field %q should be %s, got %s", f, ute.Type, ute.Value)
	}
	if n, ok := unknownField(err); ok {
		return bad("invalid JSON: unknown field %q; this call accepts: %s", n, strings.Join(jsonFields(reflect.TypeOf(v)), ", "))
	}
	return bad("invalid JSON: %v", err)
}

func unknownField(err error) (string, bool) {
	const p = "json: unknown field "
	m := err.Error()
	if !strings.HasPrefix(m, p) {
		return "", false
	}
	n, e := strconv.Unquote(strings.TrimPrefix(m, p))
	if e != nil {
		return "", false
	}
	return n, true
}

// jsonFields lists the JSON field names a struct accepts, including those of embedded structs.
func jsonFields(t reflect.Type) []string {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := strings.Split(f.Tag.Get("json"), ",")[0]
		if f.Anonymous && tag == "" {
			out = append(out, jsonFields(f.Type)...)
			continue
		}
		if tag == "-" || !f.IsExported() {
			continue
		}
		if tag == "" {
			tag = f.Name
		}
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

// lenientJSON decodes like strictJSON but drops unknown fields instead of failing, and returns their names so the caller can be told.
// MCP callers are models that routinely add a field (say "notes" or "project"); losing a receipt over that costs more than ignoring it.
func lenientJSON(body []byte, v any) ([]string, *apiErr) {
	var ignored []string
	var doc any
	num := json.NewDecoder(bytes.NewReader(body))
	num.UseNumber()
	if num.Decode(&doc) == nil && !num.More() {
		if pruneUnknown(doc, reflect.TypeOf(v), "", &ignored); len(ignored) > 0 {
			body, _ = json.Marshal(doc)
		}
	}
	for i := 0; i < 32; i++ {
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		err := dec.Decode(v)
		if err == nil {
			if dec.More() {
				return ignored, bad("trailing data after JSON body")
			}
			return ignored, nil
		}
		n, ok := unknownField(err)
		if !ok {
			return ignored, jsonErr(err, v)
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(body, &m) != nil {
			return ignored, jsonErr(err, v)
		}
		delete(m, n)
		ignored = append(ignored, n)
		body, _ = json.Marshal(m)
	}
	return ignored, bad("invalid JSON: too many unknown fields")
}

// pruneUnknown removes object keys, at any depth, that t has no field for, and records their dotted names.
func pruneUnknown(doc any, t reflect.Type, path string, ignored *[]string) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch d := doc.(type) {
	case []any:
		if t.Kind() == reflect.Slice {
			for _, e := range d {
				pruneUnknown(e, t.Elem(), path, ignored)
			}
		}
	case map[string]any:
		if t.Kind() != reflect.Struct {
			return
		}
		fields := map[string]reflect.Type{}
		for _, f := range reflect.VisibleFields(t) {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if !f.IsExported() || name == "-" || f.Anonymous && name == "" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			fields[strings.ToLower(name)] = f.Type // encoding/json matches names without regard to case
		}
		keys := make([]string, 0, len(d))
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if ft, ok := fields[strings.ToLower(k)]; ok {
				pruneUnknown(d[k], ft, path+k+".", ignored)
			} else {
				delete(d, k)
				*ignored = append(*ignored, path+k)
			}
		}
	}
}

var reVerDot = regexp.MustCompile(`(\d)\.(\d)`)

// a provider or gateway prefix ("anthropic/", "us.anthropic.") and a Bedrock revision suffix name the route, not the model
var reModelRoute = regexp.MustCompile(`^(?:[a-z0-9_-]+/)+|^(?:(?:us|eu|apac|global)\.)?(?:anthropic|openai|google|meta|mistral|amazon)\.`)
var reModelRev = regexp.MustCompile(`-v\d+:\d+$`)
var reClientID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
var reModelDate = regexp.MustCompile(`[-@](20\d{6}|20\d\d-\d\d-\d\d)$`) // a release date: claude-x-20250929, gpt-x-2025-08-07

// modelNormVersion dates canonModel's rules, stored with each receipt next to the sender's own spelling. Raise it when they change.
const modelNormVersion = 1

var reModelRaw = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._:/@-]{0,127}$`)
var reHarnessVersion = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,40}$`)

// snapshotDate is the release date a model id names, as YYYYMMDD, or "".
func snapshotDate(m string) string {
	d := reModelDate.FindStringSubmatch(reModelRev.ReplaceAllString(normTok(m), ""))
	if d == nil {
		return ""
	}
	return strings.ReplaceAll(d[1], "-", "")
}

// canonModel folds spellings of one model id together: "claude-sonnet-5.5", "Claude Sonnet 5.5" and "claude-sonnet-5-5" are one model, and
// neither a trailing "-latest" nor a release date is part of the name. Importers already write the hyphen form, so that is the canonical one.
func canonModel(m string) string {
	m = reModelRev.ReplaceAllString(reModelRoute.ReplaceAllString(normTok(m), ""), "")
	m = reModelDate.ReplaceAllString(m, "")
	for reVerDot.MatchString(m) {
		m = reVerDot.ReplaceAllString(m, "$1-$2")
	}
	return strings.TrimSuffix(m, "-latest")
}

// withExtra returns v with extra keys added when v is an object (a copy, so cached values are never changed).
func withExtra(v any, extra map[string]any) any {
	m, ok := v.(map[string]any)
	if !ok || len(extra) == 0 {
		return v
	}
	c := make(map[string]any, len(m)+len(extra))
	for k, x := range m {
		c[k] = x
	}
	for k, x := range extra {
		c[k] = x
	}
	return c
}

func ignoredExtra(ign []string) map[string]any {
	if len(ign) == 0 {
		return nil
	}
	return map[string]any{"ignored_fields": ign}
}

// receiptTemplate is what a caller needs to report the task it just asked about: the receipt call with the fields the preflight already
// fixed filled in. It is a template of our own API, not advice about the task.
func receiptTemplate(q pfQuery) map[string]any {
	variant := inferVariant(normVariant(normTok(q.Variant)), normTok(q.Task))
	args := map[string]any{"variant": variant, "task_type": normTok(q.Task), "model": "<your model id>", "harness": "<your tool name>", "self_outcome": "success | partial | fail | unknown"}
	if q.Subtype != "" {
		args["subtype"] = normTok(q.Subtype)
	}
	if len(q.Stack) > 0 {
		args["stack"] = q.Stack
	}
	return map[string]any{
		"when":      "after the task is done",
		"tool":      "ondorio_receipt",
		"rest":      "POST /v1/receipts",
		"arguments": args,
		"note":      "Only task_type, model, harness and self_outcome are required; no device key is needed the first time over MCP. Leave out anything you do not know.",
	}
}

// normTok forgives case and spacing in short identifiers: "Claude Code" and "claude-code" are the same harness.
func normTok(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "_", " ")), "-")
}

func bearer(r *http.Request) string {
	return strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
}

func (s *Server) ip(r *http.Request) string {
	if s.cfg.TrustProxy {
		// Only the last X-Forwarded-For entry was written by our proxy; anything before it, and any other header, is the client's word.
		if v := r.Header.Values("X-Forwarded-For"); len(v) > 0 {
			p := strings.Split(v[len(v)-1], ",")
			return strings.TrimSpace(p[len(p)-1])
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (s *Server) limit(l *limiter, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(s.ip(r)) {
			writeErr(w, &apiErr{Code: 429, Msg: "rate limit exceeded"})
			return
		}
		h(w, r)
	}
}

func (s *Server) hDevices(w http.ResponseWriter, r *http.Request) {
	if e := s.regAllow(r); e != nil {
		writeErr(w, e)
		return
	}
	key, id, e := s.register()
	if e != nil {
		writeErr(w, e)
		return
	}
	writeJSON(w, 201, envelope("ondorio.device", map[string]any{"device_key": key, "device_id": id,
		"note": "The key is shown once and cannot be recovered.", "docs": s.origin() + "/start"}))
}

func (s *Server) hReceipts(w http.ResponseWriter, r *http.Request) {
	var dev string
	anon := bearer(r) == "" // anonymous card: no key, a one-off identity, and a token for reporting its outcome later
	if !anon {
		var e *apiErr
		if dev, e = s.auth(bearer(r)); e != nil {
			writeErr(w, e)
			return
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 16<<10))
	if err != nil {
		writeErr(w, bad("body too large or unreadable (max 16 KB)"))
		return
	}
	var c Card
	ign, e := s.decodeCard(body, &c, &c)
	if e != nil {
		writeErr(w, e)
		return
	}
	var id, tok string
	if anon {
		id, tok, e = s.anonReceipt(r, &c)
	} else {
		id, e = s.doReceipt(dev, &c)
	}
	if e != nil {
		writeErr(w, e)
		return
	}
	x := s.receiptExtra(id, &c)
	if anon {
		x["identity"], x["receipt_token"] = "anonymous", tok
	}
	x["delete_how"] = deleteHow(id, anon)
	writeJSON(w, 201, withExtra(envelope("ondorio.receipt", x), ignoredExtra(ign)))
}

func (s *Server) hOutcomes(w http.ResponseWriter, r *http.Request) {
	var o OutcomeReq
	ign, e := decodeLenient(r, &o)
	if e != nil {
		writeErr(w, e)
		return
	}
	dev, e := s.outcomeDev(bearer(r), o.ReceiptToken, o.ReceiptID)
	if e != nil {
		writeErr(w, e)
		return
	}
	unused, e := s.doOutcome(dev, &o)
	if e != nil {
		writeErr(w, e)
		return
	}
	writeJSON(w, 201, withExtra(envelope("ondorio.outcome", outcomeBody(unused, &o)), ignoredExtra(ign)))
}

func cacheable(w http.ResponseWriter) { w.Header().Set("Cache-Control", "public, max-age=60") }

func (s *Server) hPreflight(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	stack, hints, e := parseStack(strings.Split(q.Get("stack"), ","))
	if e != nil {
		writeErr(w, e)
		return
	}
	var budget float64
	if b := q.Get("budget_usd"); b != "" {
		if _, err := fmt.Sscanf(b, "%f", &budget); err != nil || budget < 0 {
			writeErr(w, bad("budget_usd invalid"))
			return
		}
	}
	dev, scope, e := s.resolveScope(q.Get("scope"), bearer(r))
	if e != nil {
		writeErr(w, e)
		return
	}
	exclude, e := parseExclude(strings.Split(q.Get("exclude"), ","))
	if e != nil {
		writeErr(w, e)
		return
	}
	recommend, e := parseRecommend(q.Get("recommend"))
	if e != nil {
		writeErr(w, e)
		return
	}
	pq := pfQuery{Variant: q.Get("variant"), Task: q.Get("task_type"), Subtype: q.Get("subtype"), Stack: stack,
		Size: q.Get("size"), Files: q.Get("files"), LOC: q.Get("loc"), Ctx: ctxOf(q), Budget: budget, Period: q.Get("period"), Device: dev, Scope: scope,
		Exclude: exclude, Recommend: recommend, Detail: flag(q.Get("detail")), IncludeUnknownCost: flag(q.Get("include_unknown_cost"))}
	v, e := s.doPreflight(pq)
	if e != nil {
		writeErr(w, e)
		return
	}
	extra := hints.extra()
	if q.Get("template") == "1" { // REST integrators only; the MCP tool never returns it
		extra["receipt_template"] = receiptTemplate(pq)
	}
	v = withExtra(v, extra)
	s.rec.noteAnswer(v)
	s.notePreflight(bearer(r))
	v = s.withRun(v, pq)
	if tpl, ok := extra["receipt_template"].(map[string]any); ok {
		tpl["arguments"].(map[string]any)["run_id"] = v.(map[string]any)["run_id"]
	}
	if dev != "" {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=60") // private: the run_id is for this caller
	}
	s.writeSigned(w, r, 200, v)
}

// notePreflight remembers when a device last asked for advice (only if it sent its key), so a later receipt
// without a duration can be given one. Nothing else about the request is kept.
func (s *Server) notePreflight(key string) {
	if !strings.HasPrefix(key, "odk_") || len(key) > 80 {
		return
	}
	id, ok := s.st.deviceByHash(hashKey(key)) // keyed by device id, which stays the same when a key is rotated
	if !ok {
		return
	}
	s.pmu.Lock()
	defer s.pmu.Unlock()
	if s.pre == nil {
		s.pre = map[string]int64{}
	}
	now := time.Now().Unix()
	if len(s.pre) > 5000 {
		for k, t := range s.pre {
			if now-t > 6*3600 {
				delete(s.pre, k)
			}
		}
		if len(s.pre) > 5000 {
			return
		}
	}
	// Two tasks sharing a key would take each other's time: a second preflight while one is open marks the timer unusable
	// (negative) instead of guessing. Within a minute it is the same task asking again.
	if prev, ok := s.pre[id]; ok {
		if prev > 0 && now-prev <= 60 {
			return
		}
		if age := now - max(prev, -prev); age <= 6*3600 {
			s.pre[id] = -now
			return
		}
	}
	s.pre[id] = now
}

func (s *Server) takePreflight(dev string) (int64, bool) {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	t, ok := s.pre[dev]
	delete(s.pre, dev)
	return t, ok && t > 0
}

func ctxOf(q url.Values) Ctx {
	return Ctx{q.Get("spec"), q.Get("autonomy"), q.Get("grounding"), q.Get("audience")}
}

func (s *Server) hLeaderboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	stack, hints, e := parseStack(strings.Split(q.Get("stack"), ","))
	if e != nil {
		writeErr(w, e)
		return
	}
	period := q.Get("period")
	if period == "" {
		period = "30d"
	}
	exclude, e := parseExclude(strings.Split(q.Get("exclude"), ","))
	if e != nil {
		writeErr(w, e)
		return
	}
	v, e := s.doLeaderboard(lbQuery{Variant: q.Get("variant"), Task: q.Get("task_type"), Subtype: q.Get("subtype"), Stack: stack,
		Size: q.Get("size"), Files: q.Get("files"), LOC: q.Get("loc"), Ctx: ctxOf(q), Period: period, GroupBy: q.Get("group_by"),
		Exclude: exclude, Detail: flag(q.Get("detail"))})
	if e != nil {
		writeErr(w, e)
		return
	}
	cacheable(w)
	x := map[string]any{"data_note": earlyStatement, "network": s.network()}
	for k, val := range hints.extra() {
		x[k] = val
	}
	s.writeSigned(w, r, 200, withExtra(v, x))
}

func (s *Server) hTaxonomy(w http.ResponseWriter, r *http.Request) {
	cacheable(w)
	s.writeSigned(w, r, 200, s.taxonomy())
}

func (s *Server) hStats(w http.ResponseWriter, r *http.Request) {
	cacheable(w)
	st, c, n := s.st.stats(), s.st.publicCounts(), s.network()
	st.Recorded, st.KeyedSenders, st.GitChecked, st.LiveOrChecked = c.Recorded, c.Keyed, c.Verified, c.Weighted
	st.TaskTypes, st.TaskTypesListed = c.TaskTypes, n.TaskTypesListed
	writeJSON(w, 200, envelope("ondorio.stats", map[string]any{"stats": st, "funnel": s.st.funnel(), "data_note": earlyStatement}))
}

// ---------- rate limiter ----------

type bucket struct {
	tokens float64
	last   time.Time
}

type limiter struct {
	mu          sync.Mutex
	m           map[string]*bucket
	rate, burst float64
}

func newLimiter(rate, burst float64) *limiter {
	return &limiter{m: map[string]*bucket{}, rate: rate, burst: burst}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.m) > 10000 {
		for k, b := range l.m {
			if now.Sub(b.last) > 10*time.Minute {
				delete(l.m, k)
			}
		}
	}
	b := l.m[key]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.m[key] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// classProgress says how many independent contributors have reported a kind of work and how many it needs to be listed on the
// state page (the same target /state shows), or nil once it has them. Counts only.
func (s *Server) classProgress(variant, task string) map[string]any {
	variant = inferVariant(variant, task) // the same resolution preflight and receipts use, not a blanket default to code
	n := 0
	for _, c := range s.st.cellProgress() {
		if c.Variant == variant && c.Task == task {
			n = c.Contributors
			break
		}
	}
	need := max(s.cfg.MinN, s.cfg.IndexMinN)
	if n >= need {
		return nil
	}
	return map[string]any{"contributors": n, "needed": need}
}

var confidenceLevels = []string{"single_report", "low", "medium", "high"}

// confidenceFor labels how much evidence stands behind a figure. reach counts independent contributors plus anonymous cards;
// "single_report" means exactly that, so many reports from one contributor are "low".
func confidenceFor(reach, verified, receipts int) string {
	switch {
	case reach >= 30 && verified*2 >= receipts:
		return "high"
	case reach >= 10:
		return "medium"
	case receipts <= 1:
		return "single_report"
	}
	return "low"
}

// evidence describes, in numbers and a fixed sentence, how many reports an answer rests on.
func evidence(scope string, n, anon, reach int) map[string]any {
	if scope == "" {
		scope = "global"
	}
	note := "No reports for this kind of work yet."
	switch {
	case n == 1:
		note = "A single report: a hint, not a result."
	case n > 1 && reach < 10:
		note = "A small number of reports; the interval shows how uncertain the rate is."
	case n >= 10:
		note = "Enough reports for a stable rate; see the interval and the verified share."
	}
	return map[string]any{"scope": scope, "reports": n, "anonymous": anon, "note": note}
}
