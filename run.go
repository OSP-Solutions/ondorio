package main

import (
	"encoding/json"
	"strings"
	"time"
)

// A preflight answer carries a run_id: a random, content-free id. A receipt may send it back, so that the task is timed from its own
// preflight (not from whichever preflight that key made last) and so that "looked up" can be compared with "reported". The id is held
// in memory only, for a day, and is never stored: what is stored is a count per day and task type.

const (
	runTTL = 24 * time.Hour
	runMax = 20000
)

type run struct {
	at            int64
	variant, task string
}

// withRun adds a fresh run_id to a preflight answer (a copy: cached answers are never changed) and counts the lookup.
func (s *Server) withRun(v any, q pfQuery) any {
	task := normTok(q.Task)
	variant := inferVariant(normVariant(normTok(q.Variant)), task)
	id, now := "run_"+rid(10), time.Now().Unix()
	s.pmu.Lock()
	if s.runs == nil {
		s.runs = map[string]run{}
	}
	if len(s.runs) >= runMax {
		for k, r := range s.runs {
			if now-r.at > int64(runTTL/time.Second) {
				delete(s.runs, k)
			}
		}
		for k := range s.runs { // still full: make room at random, at the cost of an inferred duration
			if len(s.runs) < runMax*9/10 {
				break
			}
			delete(s.runs, k)
		}
	}
	s.runs[id] = run{now, variant, task}
	s.pmu.Unlock()
	s.st.bump("preflight:"+variant+":"+task, 1)
	return withExtra(v, map[string]any{"run_id": id})
}

// takeRun looks up a run_id and forgets it, so one lookup is counted and timed once.
func (s *Server) takeRun(id string) (run, bool) {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	r, ok := s.runs[id]
	delete(s.runs, id)
	return r, ok && time.Now().Unix()-r.at <= int64(runTTL/time.Second)
}

// bump adds to a named daily count. Names are built from fixed vocabularies only, never from what a caller typed.
func (s *Store) bump(name string, n int) {
	if n > 0 {
		s.db.Exec(`INSERT INTO day_count(day,name,n) VALUES(?,?,?) ON CONFLICT(day,name) DO UPDATE SET n=n+excluded.n`, time.Now().Unix()/86400, name, n)
	}
}

// counts sums the named daily counts with a prefix since a unix time (0 = all kept), keyed by the rest of the name.
func (s *Store) counts(prefix string, since int64) map[string]int {
	out := map[string]int{}
	rs, err := s.db.Query(`SELECT name, SUM(n) FROM day_count WHERE substr(name,1,?)=? AND day>=? GROUP BY name`, len(prefix), prefix, since/86400)
	if err != nil {
		return out
	}
	defer rs.Close()
	for rs.Next() {
		var name string
		var n int
		if rs.Scan(&name, &n) == nil {
			out[strings.TrimPrefix(name, prefix)] = n
		}
	}
	return out
}

// funnelDays is the window of the published started-to-receipt figures.
const funnelDays = 90

// funnel is how many preflights each task type served and how many receipts sent one of their run_ids back. Totals only.
func (s *Store) funnel() map[string]any {
	since := time.Now().Add(-funnelDays * 24 * time.Hour).Unix()
	started, reported := s.counts("preflight:", since), s.counts("run_receipt:", since)
	rows := []map[string]any{}
	for _, k := range keysOf(started) {
		variant, task, _ := strings.Cut(k, ":")
		rows = append(rows, map[string]any{"variant": variant, "task_type": task, "preflights": started[k], "receipts": reported[k], "ratio": r3(min(1, float64(reported[k])/float64(started[k])))})
	}
	return map[string]any{"days": funnelDays, "note": "receipts counts only reports that sent back the preflight's run_id, so it is a lower bound", "by_task": rows}
}

// ---------- field names agents try to send ----------

// knownIgnored are the field names that are tallied by name when ignored; any other is counted as "other", so no caller text is kept.
var knownIgnored = strings.Fields(`notes note project repo repository branch commit description summary title status success outcome result language languages
	framework files loc tags duration duration_seconds duration_sec duration_secs duration_ms time timestamp session_id task task_id cost cost_usd
	tokens_in tokens_out input_tokens output_tokens cached_tokens cache_read_input_tokens cache_creation_input_tokens tokens_cached total_tokens tokens_total
	tokens.input tokens.output tokens.input_tokens tokens.output_tokens tokens.cache_read tokens.cache_read_input_tokens tokens.cache_creation_input_tokens tokens.total
	model_id agent tool layers had_tests greenfield spec autonomy lines_changed files_changed errors tests feedback`)

// noteIgnored counts, once per request, which field names were sent that are not fields here.
func (s *Server) noteIgnored(names []string) {
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.ToLower(n)
		if !in(knownIgnored, n) {
			n = "other"
		}
		if !seen[n] {
			seen[n] = true
			s.st.bump("ignored:"+n, 1)
		}
	}
}

// fieldAliases are other names for figure fields whose meaning is not in doubt.
var fieldAliases = [][2]string{
	{"duration_seconds", "duration_s"}, {"duration_sec", "duration_s"}, {"duration_secs", "duration_s"}, {"duration_ms", "duration_s"},
	{"cost_usd", "cost_usd_est"},
	{"tokens_in", "tokens.in"}, {"input_tokens", "tokens.in"}, {"tokens.input", "tokens.in"}, {"tokens.input_tokens", "tokens.in"},
	{"tokens_out", "tokens.out"}, {"output_tokens", "tokens.out"}, {"tokens.output", "tokens.out"}, {"tokens.output_tokens", "tokens.out"},
	{"cached_tokens", "tokens.cached"}, {"tokens_cached", "tokens.cached"}, {"cache_read_input_tokens", "tokens.cached"},
	{"tokens.cache_read", "tokens.cached"}, {"tokens.cache_read_input_tokens", "tokens.cached"},
}

// applyAliases renames those fields in a receipt body and says which it renamed. A field already given under its own name is left
// alone, and so is a value that is not a plain non-negative number.
func applyAliases(body []byte) ([]byte, map[string]string) {
	var doc map[string]any
	d := json.NewDecoder(strings.NewReader(string(body)))
	d.UseNumber()
	if d.Decode(&doc) != nil || d.More() {
		return body, nil
	}
	lookup := func(path string, create bool) (map[string]any, string) {
		parent, key, nested := strings.Cut(path, ".")
		if !nested {
			return doc, path
		}
		m, ok := doc[parent].(map[string]any)
		if !ok && create && doc[parent] == nil {
			m = map[string]any{}
			doc[parent] = m
		}
		return m, key
	}
	// input_tokens beside a cache-write figure excludes it, while tokens.in includes it: taking it would under-count, so it is not taken
	_, apart := doc["cache_creation_input_tokens"]
	if t, ok := doc["tokens"].(map[string]any); ok && t["cache_creation_input_tokens"] != nil {
		apart = true
	}
	used := map[string]string{}
	for _, a := range fieldAliases {
		from, to := a[0], a[1]
		m, k := lookup(from, false)
		n, ok := m[k].(json.Number)
		if !ok || (apart && to == "tokens.in") {
			continue
		}
		f, err := n.Float64()
		if err != nil || f < 0 || f > 1e12 {
			continue
		}
		var v any = n
		switch {
		case from == "duration_ms":
			v = int64(f/1000 + 0.5)
		case to != "cost_usd_est":
			if _, err := n.Int64(); err != nil {
				continue
			}
		}
		dst, dk := lookup(to, true)
		if dst == nil || dst[dk] != nil {
			continue
		}
		dst[dk] = v
		delete(m, k)
		used[from] = to
	}
	if len(used) == 0 {
		return body, nil
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return body, nil
	}
	return b, used
}

// decodeCard is lenientJSON for a receipt: aliases are applied first, and the field names tried are tallied.
func (s *Server) decodeCard(body []byte, v any, c *Card) ([]string, *apiErr) {
	body, used := applyAliases(body)
	ign, e := lenientJSON(body, v)
	if e != nil {
		return ign, e
	}
	c.aliased = used
	names := append([]string{}, ign...)
	for from := range used {
		names = append(names, from)
	}
	s.noteIgnored(names)
	return ign, nil
}
