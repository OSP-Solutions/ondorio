package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Phase 2 trust: quarantine suspicious receipts, weight contributors by reputation, cap any one
// contributor's influence. A quarantined receipt still gets a 201 response, which names the reason (see treatment).
// Bursts and duplicates do not count against a device's reputation (see deviceStats).
// A sender with a device key sees every reason in /v1/me.

const (
	burstPerHour   = 40                  // live receipts from one device in an hour before the rest are quarantined
	burstImported  = 300                 // backdated (imported history) receipts per device per hour; they weigh like other self-reports until git evidence arrives
	dailyLive      = 500                 // live receipts per device per rolling 24h (imported history is counted separately)
	dailyImported  = 2000                // imported receipts per device per rolling 24h
	dupLimit       = 2                   // identical cards from one device in 24h before further copies are quarantined
	contribCap     = 3.0                 // max weight a single repo, and also a single device, can add to one model's tally
	repNewDevice   = 0.3                 // weight of a device on day 0
	repRampDays    = 14.0                // days until a device reaches full weight
	badShare       = 0.2                 // quarantined share above which a device is treated as hostile
	badWindow      = 30 * 24 * time.Hour // ...counted over the receipts it sent in this rolling window, so the mark lifts again
	badMinReceipts = 5                   // ...once it has at least this many receipts
	repBadFactor   = 0.25                // weight multiplier for hostile devices
)

// A note with a web link or instruction-like text is not stored; the rest of the card is kept (notes are never shown to agents).
var reNoteLink = regexp.MustCompile(`(?i)https?://`)

var reNoteFlags = regexp.MustCompile(`(?i)(ignore (all |any )?(previous|prior|above)|system prompt|you are now|run (this|the following)|curl |wget |\|\s*sh\b|<script)`)

// fingerprint identifies a card's content (not its note) for duplicate detection.
func fingerprint(c *Card) string {
	cp := *c
	cp.ApproachNote, cp.ClientID = "", ""
	cp.ObservedModel, cp.HarnessVersion = "", "" // diagnostics: varying them must not make a repeat look new
	cp.CardExtras, cp.Tokens.CacheWrite, cp.Tokens.Scope = CardExtras{}, nil, nil
	b, _ := json.Marshal(cp)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

// assess returns a non-empty reason when the receipt should be quarantined.
// lastHour counts receipts of the same kind (live or imported) received in the past hour.
func assess(c *Card, lastHour, dups int, imported bool) string {
	limit := burstPerHour
	if imported {
		limit = burstImported
	}
	switch {
	case lastHour >= limit:
		return "burst"
	case dups >= dupLimit:
		return "duplicate"
	case c.DurationS > 0 && c.DurationS < 3 && c.Tokens.Out > 20000:
		return "implausible-speed"
	case c.CostUSD > 500 && c.Size == "S":
		return "implausible-cost"
	}
	return ""
}

// repWeight is a contributor's weight multiplier and whether it counts toward independence thresholds.
func repWeight(st devStat, ok bool, now int64) (w float64, counts bool) {
	if !ok {
		return repNewDevice, true // unknown device id (should not happen): weigh as new
	}
	age := float64(now-st.Created) / 86400
	w = repNewDevice + (1-repNewDevice)*minF(1, age/repRampDays)
	if markedDown(st) {
		return w * repBadFactor, false
	}
	return w, true
}

// markedDown is the low-reputation mark: too large a share of a device's recent receipts were set aside.
func markedDown(st devStat) bool {
	return st.Total >= badMinReceipts && float64(st.Bad)/float64(st.Total) > badShare
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

type repCache struct {
	mu  sync.Mutex
	at  time.Time
	val map[string]devStat
}

// reputation returns a (cached for 60 s) lookup for aggregate().
func (s *Server) reputation() func(dev string) (float64, bool) {
	s.rep.mu.Lock()
	if s.rep.val == nil || time.Since(s.rep.at) > time.Minute {
		s.rep.val, s.rep.at = s.st.deviceStats(time.Now().Add(-badWindow).Unix()), time.Now()
	}
	m := s.rep.val
	s.rep.mu.Unlock()
	now := time.Now().Unix()
	return func(dev string) (float64, bool) {
		st, ok := m[dev]
		return repWeight(st, ok, now)
	}
}

var _ = strings.TrimSpace
