package main

import (
	"database/sql"
	"encoding/json"
	"strings"

	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS device(
  id TEXT PRIMARY KEY, key_hash TEXT UNIQUE NOT NULL, created INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS receipt(
  id TEXT PRIMARY KEY, ts INTEGER NOT NULL, device_id TEXT NOT NULL,
  repo_hash TEXT NOT NULL DEFAULT '', task_type TEXT NOT NULL, size TEXT NOT NULL,
  model TEXT NOT NULL, harness TEXT NOT NULL,
  tokens_in INTEGER NOT NULL DEFAULT 0, tokens_out INTEGER NOT NULL DEFAULT 0,
  duration_s INTEGER NOT NULL DEFAULT 0, cost_usd REAL NOT NULL DEFAULT 0,
  approach TEXT NOT NULL, ftags TEXT NOT NULL, note TEXT NOT NULL DEFAULT '',
  self_outcome TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS receipt_task ON receipt(task_type, ts);
CREATE INDEX IF NOT EXISTS receipt_dev ON receipt(device_id, ts);
CREATE TABLE IF NOT EXISTS receipt_stack(
  receipt_id TEXT NOT NULL, token TEXT NOT NULL, PRIMARY KEY(receipt_id, token));
CREATE INDEX IF NOT EXISTS stack_token ON receipt_stack(token);
CREATE TABLE IF NOT EXISTS outcome(
  id INTEGER PRIMARY KEY AUTOINCREMENT, receipt_id TEXT NOT NULL, ts INTEGER NOT NULL,
  source TEXT NOT NULL, committed INTEGER, ci_passed INTEGER, pr_merged INTEGER,
  survived_7d INTEGER, rewritten REAL);
CREATE INDEX IF NOT EXISTS outcome_rec ON outcome(receipt_id);
CREATE TABLE IF NOT EXISTS receipt_latest(
  receipt_id TEXT PRIMARY KEY, committed INTEGER, ci_passed INTEGER, pr_merged INTEGER, survived_7d INTEGER, rewritten REAL,
  accepted INTEGER, edited REAL, reused INTEGER, client INTEGER NOT NULL DEFAULT 0, human INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS feedback_link(
  token_hash TEXT PRIMARY KEY, receipt_id TEXT NOT NULL, exp INTEGER NOT NULL, uses INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS feedback_rec ON feedback_link(receipt_id);
-- what is left of a deleted keyed receipt, so deleting cannot reset daily limits or a low-reputation mark; no content, purged after badWindow
CREATE TABLE IF NOT EXISTS receipt_gone(device_id TEXT NOT NULL, rcv INTEGER NOT NULL, imported INTEGER NOT NULL, bad INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS gone_dev ON receipt_gone(device_id, rcv);
-- why a check has, or lacks, a result: the latest value per field and source. Kept apart from outcome, so it never counts as one.
CREATE TABLE IF NOT EXISTS outcome_status(receipt_id TEXT NOT NULL, source TEXT NOT NULL, field TEXT NOT NULL, value TEXT NOT NULL,
  ts INTEGER NOT NULL, PRIMARY KEY(receipt_id, source, field));
-- daily totals by fixed names (preflights, declined or lost cards, ignored field names); nothing about any sender
CREATE TABLE IF NOT EXISTS day_count(day INTEGER NOT NULL, name TEXT NOT NULL, n INTEGER NOT NULL, PRIMARY KEY(day, name));
`

func openStore(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

// migrate adds the columns introduced with variants/subtypes/scope to databases created by older versions.
func migrate(db *sql.DB) error {
	add := map[string][][2]string{
		"receipt": {{"variant", "TEXT NOT NULL DEFAULT 'code'"}, {"subtype", "TEXT NOT NULL DEFAULT ''"}, {"files_b", "TEXT NOT NULL DEFAULT ''"},
			{"loc_b", "TEXT NOT NULL DEFAULT ''"}, {"layers", "TEXT NOT NULL DEFAULT '[]'"}, {"had_tests", "INTEGER"}, {"greenfield", "INTEGER"},
			{"io_in", "TEXT NOT NULL DEFAULT ''"}, {"io_out", "TEXT NOT NULL DEFAULT ''"},
			{"status", "TEXT NOT NULL DEFAULT 'ok'"}, {"qreason", "TEXT NOT NULL DEFAULT ''"}, {"fp", "TEXT NOT NULL DEFAULT ''"},
			{"spec", "TEXT NOT NULL DEFAULT ''"}, {"autonomy", "TEXT NOT NULL DEFAULT ''"}, {"grounding", "TEXT NOT NULL DEFAULT ''"}, {"audience", "TEXT NOT NULL DEFAULT ''"}, {"tok_src", "TEXT NOT NULL DEFAULT ''"}, {"dur_src", "TEXT NOT NULL DEFAULT ''"}, {"derived", "TEXT NOT NULL DEFAULT ''"}, {"rcv", "INTEGER NOT NULL DEFAULT 0"}, {"imported", "INTEGER NOT NULL DEFAULT 0"}, {"token_hash", "TEXT NOT NULL DEFAULT ''"}, {"tok_cached", "INTEGER NOT NULL DEFAULT 0"},
			{"client_id", "TEXT NOT NULL DEFAULT ''"}, {"requested_model", "TEXT NOT NULL DEFAULT ''"}, {"approvals", "INTEGER"}, {"wait_s", "INTEGER"}, {"retry_of", "TEXT NOT NULL DEFAULT ''"}, {"prompted_by", "TEXT NOT NULL DEFAULT ''"},
			{"model_raw", "TEXT NOT NULL DEFAULT ''"}, {"model_norm", "INTEGER NOT NULL DEFAULT 0"}, {"observed_model", "TEXT NOT NULL DEFAULT ''"}, {"harness_version", "TEXT NOT NULL DEFAULT ''"}, {"extra", "TEXT NOT NULL DEFAULT ''"},
			// why a stack or size is absent ("missing"), or that the size was worked out from scope ("derived")
			{"stack_state", "TEXT NOT NULL DEFAULT ''"}, {"size_state", "TEXT NOT NULL DEFAULT ''"}},
		"device":  {{"kind", "TEXT NOT NULL DEFAULT 'device'"}},
		"outcome": {{"accepted", "INTEGER"}, {"edited", "REAL"}, {"reused", "INTEGER"}},
		// which signals came from a git check or the rating link (bit per signal), and whether sources disagree; NULL until rebuilt from the history
		"receipt_latest": {{"by_client", "INTEGER"}, {"by_human", "INTEGER"}, {"by_late", "INTEGER NOT NULL DEFAULT 0"}, {"disputed", "INTEGER"}},
	}
	for table, cols := range add {
		have := map[string]bool{}
		rs, err := db.Query("PRAGMA table_info(" + table + ")")
		if err != nil {
			return err
		}
		for rs.Next() {
			var cid, notnull, pk int
			var name, typ string
			var dflt any
			rs.Scan(&cid, &name, &typ, &notnull, &dflt, &pk)
			have[name] = true
		}
		rs.Close()
		for _, c := range cols {
			if !have[c[0]] {
				if _, err := db.Exec("ALTER TABLE " + table + " ADD COLUMN " + c[0] + " " + c[1]); err != nil {
					return err
				}
			}
		}
	}
	if _, err := db.Exec(`UPDATE receipt SET variant='normal' WHERE variant='general'`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS receipt_cls ON receipt(variant, task_type, subtype, ts)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS receipt_client ON receipt(client_id) WHERE client_id<>''`); err != nil {
		return err
	}
	if err := foldStackAliases(db); err != nil {
		return err
	}
	return backfillLatest(db)
}

// foldStackAliases rewrites stack tokens stored before normalization existed ("ts" -> "typescript"), so old receipts join the right stack.
func foldStackAliases(db *sql.DB) error {
	for alias, canon := range stackAliases {
		if _, err := db.Exec(`INSERT OR IGNORE INTO receipt_stack(receipt_id, token) SELECT receipt_id, ? FROM receipt_stack WHERE token=?`, canon, alias); err != nil {
			return err
		}
		if _, err := db.Exec(`DELETE FROM receipt_stack WHERE token=?`, alias); err != nil {
			return err
		}
	}
	return nil
}

// outcomeCols are the outcome signals; their order is the order of the source bits (bCommitted...).
var outcomeCols = []string{"committed", "ci_passed", "pr_merged", "survived_7d", "rewritten", "accepted", "edited", "reused"}

// backfillLatest (re)builds receipt_latest from the outcome history for receipts that have no row or one missing a derived column.
func backfillLatest(db *sql.DB) error {
	rs, err := db.Query(`SELECT DISTINCT o.receipt_id FROM outcome o JOIN receipt r ON r.id=o.receipt_id
		LEFT JOIN receipt_latest l ON l.receipt_id=o.receipt_id WHERE l.by_client IS NULL OR l.disputed IS NULL`)
	if err != nil {
		return err
	}
	defer rs.Close()
	var ids []string
	for rs.Next() {
		var id string
		if err := rs.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rs.Err(); err != nil {
		return err
	}
	rs.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if err := refreshLatest(tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// signal is the current value of one outcome signal, with who sent it and when.
type signal struct {
	val    any
	rank   int
	source string
	ts     int64
}

// outcomeRec is one stored outcome row; vals follows outcomeCols.
type outcomeRec struct {
	id, ts int64
	source string
	vals   []any
}

// readHistory returns a receipt's outcome rows, oldest first.
func readHistory(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, receiptID string) ([]outcomeRec, error) {
	rs, err := q.Query(`SELECT id,source,ts,`+strings.Join(outcomeCols, ",")+` FROM outcome WHERE receipt_id=? ORDER BY id`, receiptID)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []outcomeRec
	for rs.Next() {
		r := outcomeRec{vals: make([]any, len(outcomeCols))}
		dst := []any{&r.id, &r.source, &r.ts}
		for i := range r.vals {
			dst = append(dst, &r.vals[i])
		}
		if err := rs.Scan(dst...); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// rankSignals reads a receipt's history. Each signal is ranked on its own: the value from the most trusted source that sent it (git
// checks from the client, then the rating link, then the agent or a late rating) wins, and the newest among equals. A signal a
// stronger source did not send is kept. Indexes follow outcomeCols.
func rankSignals(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, receiptID string) ([]signal, error) {
	hist, err := readHistory(q, receiptID)
	if err != nil {
		return nil, err
	}
	return rankReports(hist), nil
}

func rankReports(hist []outcomeRec) []signal {
	out := make([]signal, len(outcomeCols))
	for _, r := range hist {
		n := map[string]int{"client": 2, "human": 1}[r.source]
		for i, v := range r.vals {
			if v != nil && (out[i].val == nil || n >= out[i].rank) {
				out[i] = signal{v, n, r.source, r.ts}
			}
		}
	}
	return out
}

// isYesNo is false for the two shares (rewritten, edited).
func isYesNo(i int) bool { return outcomeCols[i] != "rewritten" && outcomeCols[i] != "edited" }

// disputedReports is true when two sources gave opposite answers to the same yes/no signal that counts for this kind of work
// (reused does not; accepted does not for code).
func disputedReports(hist []outcomeRec, code bool) bool {
	type said struct {
		source string
		v      any
	}
	for i, name := range outcomeCols {
		if !isYesNo(i) || name == "reused" || code && name == "accepted" {
			continue
		}
		seen := map[said]bool{}
		for _, r := range hist {
			v := r.vals[i]
			if v == nil || seen[said{r.source, v}] {
				continue
			}
			for o := range seen {
				if o.source != r.source && o.v != v {
					return true
				}
			}
			seen[said{r.source, v}] = true
		}
	}
	return false
}

// outcomeKeep is how many outcome rows a receipt may hold before the repeated ones are removed.
const outcomeKeep = 32

// stillNeeded lists the rows that say something no newer row of the same source says: the newest of each yes/no answer and of each
// share. Ranking and disputes come out the same from these alone. They are at most 14 per source (six yes/no signals with two
// answers, two shares), so nothing is ever refused and a stronger source can always add its own.
func stillNeeded(hist []outcomeRec) []any {
	type key struct {
		source string
		signal int
		v      any
	}
	seen := map[key]bool{}
	var keep []any
	for j := len(hist) - 1; j >= 0; j-- {
		r, needed := hist[j], false
		for i, v := range r.vals {
			if v == nil {
				continue
			}
			k := key{r.source, i, nil}
			if isYesNo(i) {
				k.v = v
			}
			if !seen[k] {
				seen[k], needed = true, true
			}
		}
		if needed {
			keep = append(keep, r.id)
		}
	}
	return keep
}

// refreshLatest rewrites a receipt's row in receipt_latest, and first trims a history that has grown long with repeats.
func refreshLatest(tx *sql.Tx, receiptID string) error {
	hist, err := readHistory(tx, receiptID)
	if err != nil {
		return err
	}
	if len(hist) > outcomeKeep {
		if keep := stillNeeded(hist); len(keep) > 0 && len(keep) < len(hist) {
			ph := strings.TrimSuffix(strings.Repeat("?,", len(keep)), ",")
			if _, err := tx.Exec(`DELETE FROM outcome WHERE receipt_id=? AND id NOT IN (`+ph+`)`, append([]any{receiptID}, keep...)...); err != nil {
				return err
			}
		}
	}
	var variant string
	if err := tx.QueryRow(`SELECT variant FROM receipt WHERE id=?`, receiptID).Scan(&variant); err != nil && err != sql.ErrNoRows {
		return err
	}
	sig := rankReports(hist)
	args := []any{receiptID}
	var byClient, byHuman, byLate uint8
	for i, x := range sig {
		args = append(args, x.val)
		switch {
		case x.val == nil:
		case x.rank == 2:
			byClient |= 1 << i
		case x.rank == 1:
			byHuman |= 1 << i
		case x.source == "late":
			byLate |= 1 << i
		}
	}
	args = append(args, byClient != 0, byHuman != 0, byClient, byHuman, byLate, disputedReports(hist, variant == variantCode))
	_, err = tx.Exec(`INSERT OR REPLACE INTO receipt_latest(receipt_id,`+strings.Join(outcomeCols, ",")+`,client,human,by_client,by_human,by_late,disputed)
		VALUES(?`+strings.Repeat(",?", len(args)-1)+`)`, args...)
	return err
}

// insertStatus keeps the latest value of each status field a report carried, per source.
func (s *Store) insertStatus(receiptID string, ts int64, o *OutcomeReq) error {
	for _, f := range o.statusFields() {
		if len(*f.raw) == 0 {
			continue
		}
		if _, err := s.db.Exec(`INSERT INTO outcome_status(receipt_id,source,field,value,ts) VALUES(?,?,?,?,?)
			ON CONFLICT(receipt_id,source,field) DO UPDATE SET value=excluded.value, ts=excluded.ts`, receiptID, o.Source, f.name, string(*f.raw), ts); err != nil {
			return err
		}
	}
	return nil
}

// treatment reads back how a stored card was treated, for a resend whose first answer was lost.
func (s *Store) treatment(id string) map[string]any {
	var status, reason, self, derived string
	var anon bool
	if s.db.QueryRow(`SELECT status,qreason,self_outcome,derived,device_id LIKE 'an\_%' ESCAPE '\' FROM receipt WHERE id=?`, id).Scan(&status, &reason, &self, &derived, &anon) != nil {
		return nil
	}
	return treatment(status, reason, self, derived, anon)
}

func (s *Store) createDevice(id, keyHash string, ts int64) error {
	_, err := s.db.Exec(`INSERT INTO device(id,key_hash,created) VALUES(?,?,?)`, id, keyHash, ts)
	return err
}

// createAnon makes a one-off identity for a single keyless card. It has no key (the hash is a placeholder no key can match).
func (s *Store) createAnon(id string, ts int64) error {
	_, err := s.db.Exec(`INSERT INTO device(id,key_hash,created,kind) VALUES(?,?,?,'anon')`, id, "anon:"+id, ts)
	return err
}

func (s *Store) dropAnon(id string) { s.db.Exec(`DELETE FROM device WHERE id=? AND kind='anon'`, id) }

func (s *Store) setReceiptToken(id, hash string) {
	s.db.Exec(`UPDATE receipt SET token_hash=? WHERE id=?`, hash, id)
}

// deviceByReceiptToken returns the owner of a receipt when the hash of its outcome token matches.
func (s *Store) deviceByReceiptToken(receiptID, hash string) (string, bool) {
	var dev string
	if err := s.db.QueryRow(`SELECT device_id FROM receipt WHERE id=? AND token_hash<>'' AND token_hash=?`, receiptID, hash).Scan(&dev); err != nil {
		return "", false
	}
	return dev, true
}

// anonDupCount counts identical cards that were accepted among all anonymous receipts since the given time. Copies already set aside
// are left out, so they do not keep the shared allowance full.
func (s *Store) anonDupCount(fp string, since int64) int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE fp=? AND status='ok' AND device_id LIKE 'an\_%' ESCAPE '\' AND COALESCE(NULLIF(rcv,0),ts)>=?`, fp, since).Scan(&n)
	return n
}

func (s *Store) deviceByHash(h string) (string, bool) {
	var id string
	if err := s.db.QueryRow(`SELECT id FROM device WHERE key_hash=?`, h).Scan(&id); err != nil {
		return "", false
	}
	return id, true
}

type receiptRec struct {
	ID, DeviceID   string
	TS             int64
	Card           *Card
	Status         string // ok | quarantined
	QReason, FP    string
	RCV            int64 // when the server received it (ts is when the work happened)
	Imported       int
	TokSrc, DurSrc string // "", reported, measured (by the client) or inferred (preflight to receipt gap)
}

func (s *Store) insertReceipt(r receiptRec) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c := r.Card
	ap, _ := json.Marshal(c.Approach)
	ft, _ := json.Marshal(c.FailureTags)
	ly, _ := json.Marshal(append([]string{}, c.Scope.Layers...))
	_, err = tx.Exec(`INSERT INTO receipt(id,ts,device_id,repo_hash,task_type,size,model,harness,
		tokens_in,tokens_out,duration_s,cost_usd,approach,ftags,note,self_outcome,
		variant,subtype,files_b,loc_b,layers,had_tests,greenfield,io_in,io_out,spec,autonomy,grounding,audience,status,qreason,fp,tok_src,dur_src,derived,rcv,imported,tok_cached,client_id,requested_model,approvals,wait_s,retry_of,prompted_by,model_raw,model_norm,observed_model,harness_version,extra,stack_state,size_state)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.TS, r.DeviceID, c.RepoHash, c.TaskType, c.Size, c.Model, c.Harness,
		c.Tokens.In, c.Tokens.Out, c.DurationS, c.CostUSD, string(ap), string(ft), c.ApproachNote, c.SelfOutcome,
		c.Variant, c.Subtype, c.Scope.Files, c.Scope.LOC, string(ly), nb(c.Scope.HadTests), nb(c.Scope.Greenfield), c.Scope.Input, c.Scope.Output, c.Scope.Spec, c.Scope.Autonomy, c.Scope.Grounding, c.Scope.Audience, r.Status, r.QReason, r.FP, r.TokSrc, r.DurSrc, c.DerivedFrom, r.RCV, r.Imported, c.Tokens.Cached, c.ClientID, c.RequestedModel, c.Approvals, c.WaitS, c.RetryOf, c.PromptedBy, c.modelRaw, modelNormVersion, c.ObservedModel, c.HarnessVersion, c.stored(), c.stackState(), c.sizeState())
	if err != nil {
		return err
	}
	for _, t := range c.Stack {
		if _, err = tx.Exec(`INSERT OR IGNORE INTO receipt_stack(receipt_id,token) VALUES(?,?)`, r.ID, t); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// receiptByClientID finds a card already stored under the sender's random resend id, among one device's receipts or, for dev "",
// among the anonymous ones.
func (s *Store) receiptByClientID(cid, dev string) (id string, ok bool) {
	who, args := `device_id=?`, []any{cid, dev}
	if dev == "" {
		who, args = `device_id LIKE 'an\_%' ESCAPE '\'`, []any{cid}
	}
	err := s.db.QueryRow(`SELECT id FROM receipt WHERE client_id=? AND `+who+` LIMIT 1`, args...).Scan(&id)
	return id, err == nil
}

func (s *Store) receiptOwner(id string) (string, bool) {
	var d string
	if err := s.db.QueryRow(`SELECT device_id FROM receipt WHERE id=?`, id).Scan(&d); err != nil {
		return "", false
	}
	return d, true
}

// outranked lists the signals of a report that will change nothing: a stronger source already sent the same signal, or its
// signals already decide success or failure, or the signal does not apply to code work. edited and reused of normal work also
// feed their own figures, so only the first of those reasons applies to them.
func (s *Store) outranked(receiptID string, o *OutcomeReq) []string {
	var variant string
	if s.db.QueryRow(`SELECT variant FROM receipt WHERE id=?`, receiptID).Scan(&variant) != nil {
		return nil
	}
	have := make([]any, len(outcomeCols))
	var byClient, byHuman uint8
	dst := []any{}
	for i := range have {
		dst = append(dst, &have[i])
	}
	err := s.db.QueryRow(`SELECT `+strings.Join(outcomeCols, ",")+`,COALESCE(by_client,0),COALESCE(by_human,0) FROM receipt_latest WHERE receipt_id=?`, receiptID).
		Scan(append(dst, &byClient, &byHuman)...)
	code := variant == variantCode
	cur := recRow{byClient: byClient, byHuman: byHuman}
	if err == nil {
		b := func(v any) *bool {
			n, ok := v.(int64)
			if !ok {
				return nil
			}
			x := n == 1
			return &x
		}
		f := func(v any) *float64 {
			switch n := v.(type) {
			case float64:
				return &n
			case int64:
				x := float64(n)
				return &x
			}
			return nil
		}
		cur.committed, cur.ci, cur.pr, cur.surv, cur.rewritten = b(have[0]), b(have[1]), b(have[2]), b(have[3]), f(have[4])
		if !code {
			cur.accepted, cur.edited, cur.reused = b(have[5]), f(have[6]), b(have[7])
		}
	}
	decidedBy := -1
	for _, t := range []struct {
		mask uint8
		rank int
	}{{byClient, 2}, {byClient | byHuman, 1}, {0xff, 0}} {
		if _, decided := verdict(cur.only(t.mask)); decided {
			decidedBy = t.rank
			break
		}
	}
	rank := map[string]int{"client": 2, "human": 1}[o.Source]
	sent := []bool{o.Committed != nil, o.CIPassed != nil, o.PRMerged != nil, o.Survived7d != nil, o.Rewritten != nil, o.Accepted != nil, o.Edited != nil, o.Reused != nil}
	var out []string
	for i, name := range outcomeCols {
		if !sent[i] {
			continue
		}
		bit := uint8(1) << i
		held := -1
		switch {
		case have[i] == nil:
		case byClient&bit != 0:
			held = 2
		case byHuman&bit != 0:
			held = 1
		default:
			held = 0
		}
		ownFigure := !code && (bit == bEdited || bit == bReused)
		if held > rank || decidedBy > rank && !ownFigure || code && bit >= bAccepted {
			out = append(out, name)
		}
	}
	return out
}

func (s *Store) insertOutcome(receiptID string, ts int64, o *OutcomeReq) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO outcome(receipt_id,ts,source,committed,ci_passed,pr_merged,survived_7d,rewritten,accepted,edited,reused)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, receiptID, ts, o.Source, nb(o.Committed), nb(o.CIPassed), nb(o.PRMerged), nb(o.Survived7d), o.Rewritten,
		nb(o.Accepted), o.Edited, nb(o.Reused)); err != nil {
		return err
	}
	if err := refreshLatest(tx, receiptID); err != nil {
		return err
	}
	return tx.Commit()
}

func nb(b *bool) any {
	if b == nil {
		return nil
	}
	if *b {
		return 1
	}
	return 0
}

// recRow is one receipt with its latest outcome signals and the attributes a query can filter on.
type recRow struct {
	id                      string
	dev                     string
	model, indep, self      string
	cost                    float64
	dur                     int
	approach, ftags         []string
	committed, ci, pr, surv *bool
	accepted, reused        *bool
	byLate                  uint8 // signals that came from a rating given after its link expired
	rewritten, edited       *float64
	client                  bool
	human                   bool   // a person (not software or the agent) gave the signal, via a feedback link
	byClient, byHuman       uint8  // which signals each of those two sources sent (bCommitted...)
	derived                 string // where the approach came from (own|ondorio|docs|other|"")
	anon                    bool   // sent without a device key
	imported                bool   // imported history
	ts                      int64  // when the attempt was recorded
	// attributes, so one broad load can be narrowed in memory (see matchRow)
	subtype, size, files, loc           string
	spec, autonomy, grounding, audience string
	stack                               []string
	durSrc                              string // how the duration was come by: reported, measured or inferred
	wait                                *int   // seconds spent waiting for a person, when sent
	match                               string // how the client tied its commit to the task
	raw                                 string // the model id as the sender spelled it; "" on receipts stored before it was kept
	disputed                            bool   // two sources gave opposite answers to the same yes/no signal
}

type filter struct {
	variant, task, subtype, size, files, loc string
	stack                                    []string // a row must carry all of these tokens
	since                                    int64
	device                                   string // only this device's receipts (scope "me")
	id                                       string // only this receipt
	Ctx
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range in {
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// matchRow applies the non-SQL part of a filter to a loaded row: preflight loads a task once and narrows it per level in memory.
func matchRow(f filter, r *recRow) bool {
	for _, c := range [][2]string{{f.subtype, r.subtype}, {f.size, r.size}, {f.files, r.files}, {f.loc, r.loc},
		{f.Spec, r.spec}, {f.Autonomy, r.autonomy}, {f.Grounding, r.grounding}, {f.Audience, r.audience}} {
		if c[0] != "" && c[0] != c[1] {
			return false
		}
	}
	for _, t := range uniq(f.stack) {
		if !in(r.stack, t) {
			return false
		}
	}
	return true
}

func (s *Store) rows(f filter) ([]recRow, error) {
	where := []string{"r.task_type=?", "r.status='ok'"} // quarantined receipts never reach an aggregate
	args := []any{f.task}
	for col, v := range map[string]string{"variant": f.variant, "subtype": f.subtype, "size": f.size, "files_b": f.files, "loc_b": f.loc,
		"spec": f.Spec, "autonomy": f.Autonomy, "grounding": f.Grounding, "audience": f.Audience} {
		if v != "" {
			where = append(where, "r."+col+"=?")
			args = append(args, v)
		}
	}
	if st := uniq(f.stack); len(st) > 0 { // all of the tokens, not any: ["typescript","nextjs"] must not match plain TypeScript work
		ph := strings.TrimSuffix(strings.Repeat("?,", len(st)), ",")
		where = append(where, "(SELECT COUNT(DISTINCT s.token) FROM receipt_stack s WHERE s.receipt_id=r.id AND s.token IN ("+ph+"))=?")
		for _, t := range st {
			args = append(args, t)
		}
		args = append(args, len(st))
	}
	if f.since > 0 {
		where = append(where, "r.ts>=?")
		args = append(args, f.since)
	}
	if f.device != "" {
		where = append(where, "r.device_id=?")
		args = append(args, f.device)
	}
	if f.id != "" {
		where = append(where, "r.id=?")
		args = append(args, f.id)
	}
	q := `SELECT r.device_id, r.model, COALESCE(NULLIF(r.repo_hash,''), r.device_id), r.self_outcome, r.cost_usd, r.duration_s,
		r.approach, r.ftags, l.committed, l.ci_passed, l.pr_merged, l.survived_7d, l.rewritten,
		CASE WHEN r.variant<>'code' THEN l.accepted END, CASE WHEN r.variant<>'code' THEN l.edited END, CASE WHEN r.variant<>'code' THEN l.reused END,
		COALESCE(l.client,0), COALESCE(l.human,0), COALESCE(l.by_client,0), COALESCE(l.by_human,0), COALESCE(l.by_late,0), r.ts, r.derived,
		r.subtype, r.size, r.files_b, r.loc_b, r.spec, r.autonomy, r.grounding, r.audience,
		COALESCE((SELECT group_concat(s.token) FROM receipt_stack s WHERE s.receipt_id=r.id),''), r.device_id LIKE 'an\_%' ESCAPE '\', r.imported, r.id, r.model_raw,
		COALESCE(l.disputed,0), r.dur_src, r.wait_s, COALESCE(TRIM(m.value,'"'),'')
		FROM receipt r LEFT JOIN receipt_latest l ON l.receipt_id=r.id
		LEFT JOIN outcome_status m ON m.receipt_id=r.id AND m.source='client' AND m.field='match'
		WHERE ` + strings.Join(where, " AND ") + ` ORDER BY r.ts DESC LIMIT 200000`
	rs, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []recRow
	for rs.Next() {
		var r recRow
		var ap, ft, stk string
		var c, ci, pr, sv, acc, reu, wait sql.NullInt64
		var rw, ed sql.NullFloat64
		var cl, hu, an, imp int
		if err := rs.Scan(&r.dev, &r.model, &r.indep, &r.self, &r.cost, &r.dur, &ap, &ft, &c, &ci, &pr, &sv, &rw, &acc, &ed, &reu, &cl, &hu, &r.byClient, &r.byHuman, &r.byLate, &r.ts, &r.derived,
			&r.subtype, &r.size, &r.files, &r.loc, &r.spec, &r.autonomy, &r.grounding, &r.audience, &stk, &an, &imp, &r.id, &r.raw, &r.disputed, &r.durSrc, &wait, &r.match); err != nil {
			return nil, err
		}
		if wait.Valid {
			w := int(wait.Int64)
			r.wait = &w
		}
		json.Unmarshal([]byte(ap), &r.approach)
		json.Unmarshal([]byte(ft), &r.ftags)
		if stk != "" {
			r.stack = strings.Split(stk, ",")
		}
		r.committed, r.ci, r.pr, r.surv = nbool(c), nbool(ci), nbool(pr), nbool(sv)
		r.accepted, r.reused = nbool(acc), nbool(reu)
		if rw.Valid {
			r.rewritten = &rw.Float64
		}
		if ed.Valid {
			r.edited = &ed.Float64
		}
		r.client, r.human, r.anon, r.imported = cl == 1, hu == 1, an == 1, imp == 1
		out = append(out, r)
	}
	return out, rs.Err()
}

func nbool(n sql.NullInt64) *bool {
	if !n.Valid {
		return nil
	}
	b := n.Int64 == 1
	return &b
}

type Stats struct {
	Receipts  int `json:"receipts"`
	Devices   int `json:"devices"`
	Verified  int `json:"receipts_with_verified_outcome"`
	Anonymous int `json:"anonymous_receipts"`
	// The figures /state shows. devices counts every key ever registered, including ones that never sent; keyed_senders does not.
	Recorded        int `json:"recorded"`
	KeyedSenders    int `json:"keyed_senders"`
	GitChecked      int `json:"git_checked"`
	LiveOrChecked   int `json:"live_or_git_checked"`
	TaskTypes       int `json:"task_types"`
	TaskTypesListed int `json:"task_types_listed"`
	// SetAside counts stored receipts that were set aside, by reason; the reasons are the fixed ones of assess.
	SetAside map[string]int `json:"set_aside"`
}

func (s *Store) stats() Stats {
	var st Stats
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt`).Scan(&st.Receipts)
	s.db.QueryRow(`SELECT COUNT(*) FROM device WHERE kind<>'anon'`).Scan(&st.Devices)
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE device_id LIKE 'an\_%' ESCAPE '\'`).Scan(&st.Anonymous)
	s.db.QueryRow(`SELECT COUNT(DISTINCT receipt_id) FROM outcome WHERE source='client'`).Scan(&st.Verified)
	st.SetAside = map[string]int{}
	for _, reason := range []string{"burst", "duplicate", "implausible-speed", "implausible-cost"} {
		var n int
		s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE status='quarantined' AND qreason=?`, reason).Scan(&n)
		st.SetAside[reason] = n
	}
	return st
}

type combo struct{ Task, Stack string }

// combos lists task/stack pairs with at least minN receipts, for sitemap pages.
func (s *Store) combos(minN int) []combo {
	rs, err := s.db.Query(`SELECT r.task_type, s.token FROM receipt r JOIN receipt_stack s ON s.receipt_id=r.id WHERE r.status='ok' AND s.token<>'unknown'
		GROUP BY r.task_type, s.token HAVING `+contributorsSQL+`>=? LIMIT 2000`, minN)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var out []combo
	for rs.Next() {
		var c combo
		rs.Scan(&c.Task, &c.Stack)
		out = append(out, c)
	}
	return out
}

// contributorsSQL counts the independent contributors in a group of receipts aliased r. Keyless cards (an_ identities) are one-off,
// so counting them would let one sender pass any minimum.
const contributorsSQL = `MIN(COUNT(DISTINCT CASE WHEN r.device_id NOT LIKE 'an\_%' ESCAPE '\' THEN COALESCE(NULLIF(r.repo_hash,''), r.device_id) END), ` +
	`COUNT(DISTINCT CASE WHEN r.device_id NOT LIKE 'an\_%' ESCAPE '\' THEN r.device_id END))`

// catCount is a (variant, task, subtype) cell with enough independent contributors to be worth a page.
type catCount struct{ Variant, Task, Subtype string }

// categories lists variant/task (subtype "") and variant/task/subtype cells with at least minN independent contributors.
func (s *Store) categories(minN int) (tasks, subs []catCount) {
	q := func(sub bool) []catCount {
		col, group := "''", "r.variant, r.task_type"
		if sub {
			col, group = "r.subtype", "r.variant, r.task_type, r.subtype"
		}
		rs, err := s.db.Query(`SELECT r.variant, r.task_type, `+col+` FROM receipt r `+
			`WHERE r.status='ok' AND `+map[bool]string{true: "r.subtype != ''", false: "1=1"}[sub]+` GROUP BY `+group+
			` HAVING `+contributorsSQL+`>=? LIMIT 2000`, minN)
		if err != nil {
			return nil
		}
		defer rs.Close()
		var out []catCount
		for rs.Next() {
			var c catCount
			rs.Scan(&c.Variant, &c.Task, &c.Subtype)
			out = append(out, c)
		}
		return out
	}
	return q(false), q(true)
}

func (s *Store) lastReceipt() int64 {
	var ts int64
	s.db.QueryRow(`SELECT COALESCE(MAX(ts),0) FROM receipt`).Scan(&ts)
	return ts
}

// ---------- trust support ----------

type devStat struct {
	Created    int64
	Total, Bad int
}

// deviceStats returns, per device, when it registered and how many of the receipts it sent since the given time were quarantined.
// Receipts deleted since then still count. Burst receipts are left out altogether (a parallel fleet on one key is not hostile,
// and must not dilute the share either); a duplicate counts as sent but not as bad.
func (s *Store) deviceStats(since int64) map[string]devStat {
	out := map[string]devStat{}
	rs, err := s.db.Query(`SELECT d.id, d.created, COUNT(r.device_id), COALESCE(SUM(r.bad),0) FROM device d LEFT JOIN (
			SELECT device_id, status='quarantined' AND qreason<>'duplicate' AS bad FROM receipt WHERE COALESCE(NULLIF(rcv,0),ts)>=?1 AND qreason<>'burst'
			UNION ALL SELECT device_id, bad FROM receipt_gone WHERE rcv>=?1 AND bad>=0) r ON r.device_id=d.id
		WHERE d.kind<>'anon' GROUP BY d.id`, since)
	if err != nil {
		return out
	}
	defer rs.Close()
	for rs.Next() {
		var id string
		var st devStat
		rs.Scan(&id, &st.Created, &st.Total, &st.Bad)
		out[id] = st
	}
	return out
}

func (s *Store) countSince(dev string, since int64) int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE device_id=? AND COALESCE(NULLIF(rcv,0),ts)>=?`, dev, since).Scan(&n)
	return n
}

// sentSince lists the receive times of a device's receipts of one kind (live 0, imported 1) since a time, deleted ones included.
const sentSince = `(SELECT COALESCE(NULLIF(rcv,0),ts) AS t FROM receipt WHERE device_id=?1 AND imported=?2 AND COALESCE(NULLIF(rcv,0),ts)>=?3
	UNION ALL SELECT rcv FROM receipt_gone WHERE device_id=?1 AND imported=?2 AND rcv>=?3)`

// countSinceKind counts receipts received since the given time that are imported history (or not): live bursts and imports
// are limited separately, so importing history does not use up a device's live budget. Deleting a receipt does not give it back.
func (s *Store) countSinceKind(dev string, since int64, imported int) int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM `+sentSince, dev, imported, since).Scan(&n)
	return n
}

// oldestRcv is the receive time of the oldest receipt of a kind (live 0, imported 1) from this device since the given time, or 0.
func (s *Store) oldestRcv(dev string, since int64, imported int) int64 {
	var t sql.NullInt64
	s.db.QueryRow(`SELECT MIN(t) FROM `+sentSince, dev, imported, since).Scan(&t)
	return t.Int64
}

func (s *Store) dupCount(dev, fp string, since int64) int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE device_id=? AND fp=? AND COALESCE(NULLIF(rcv,0),ts)>=?`, dev, fp, since).Scan(&n)
	return n
}

func (s *Store) quarantineCount() int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE status='quarantined'`).Scan(&n)
	return n
}

// ---------- device lifecycle ----------

// rotateDevice replaces a device's key hash; the old key stops working at once and the device keeps its receipts.
func (s *Store) rotateDevice(id, newHash string) error {
	_, err := s.db.Exec(`UPDATE device SET key_hash=? WHERE id=?`, newHash, id)
	return err
}

// revokeDevice makes a device's key unusable while keeping its receipts (they still count; they just cannot be extended or amended).
func (s *Store) revokeDevice(id string) error {
	_, err := s.db.Exec(`UPDATE device SET key_hash=? WHERE id=?`, "revoked:"+id, id)
	return err
}

// forgetDevice deletes a device and everything it contributed. Returns how many receipts were removed.
func (s *Store) forgetDevice(id string) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	mine := `(SELECT id FROM receipt WHERE device_id=?)`
	for _, t := range []string{"outcome", "outcome_status", "receipt_latest", "receipt_stack", "feedback_link"} {
		col := "receipt_id"
		if _, err := tx.Exec(`DELETE FROM `+t+` WHERE `+col+` IN `+mine, id); err != nil {
			return 0, err
		}
	}
	res, err := tx.Exec(`DELETE FROM receipt WHERE device_id=?`, id)
	if err != nil {
		return 0, err
	}
	for _, q := range []string{`DELETE FROM receipt_gone WHERE device_id=?`, `DELETE FROM device WHERE id=?`} {
		if _, err := tx.Exec(q, id); err != nil {
			return 0, err
		}
	}
	n, _ := res.RowsAffected()
	return int(n), tx.Commit()
}

// countedFailure is true when the receipt counts as a failure in results. A set-aside one counts as nothing.
func (s *Store) countedFailure(id string) bool {
	var task string
	if s.db.QueryRow(`SELECT task_type FROM receipt WHERE id=?`, id).Scan(&task) != nil {
		return false
	}
	rows, err := s.rows(filter{task: task, id: id})
	if err != nil || len(rows) != 1 {
		return false
	}
	score, weight, _ := evaluate(&rows[0])
	return weight > 0 && score == 0
}

// deleteReceipt removes one receipt and everything derived from it; false when there is no such receipt. A keyed receipt leaves a
// content-free mark (see receipt_gone); a keyless one takes its one-off identity with it.
func (s *Store) deleteReceipt(id string) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM outcome WHERE receipt_id=?`,
		`DELETE FROM outcome_status WHERE receipt_id=?`,
		`DELETE FROM receipt_latest WHERE receipt_id=?`,
		`DELETE FROM receipt_stack WHERE receipt_id=?`,
		`DELETE FROM feedback_link WHERE receipt_id=?`,
		`INSERT INTO receipt_gone(device_id,rcv,imported,bad) SELECT device_id, COALESCE(NULLIF(rcv,0),ts), imported,
			CASE WHEN qreason='burst' THEN -1 ELSE status='quarantined' AND qreason<>'duplicate' END FROM receipt WHERE id=? AND device_id NOT LIKE 'an\_%' ESCAPE '\'`,
		`DELETE FROM device WHERE kind='anon' AND id=(SELECT device_id FROM receipt WHERE id=?)`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return false, err
		}
	}
	res, err := tx.Exec(`DELETE FROM receipt WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, tx.Commit()
}

// ---------- feedback links ----------

func (s *Store) createFeedbackLink(hash, receiptID string, exp int64) error {
	_, err := s.db.Exec(`INSERT INTO feedback_link(token_hash,receipt_id,exp) VALUES(?,?,?)`, hash, receiptID, exp)
	return err
}

func (s *Store) feedbackLink(hash string) (receiptID string, exp int64, uses int, ok bool) {
	if err := s.db.QueryRow(`SELECT receipt_id, exp, uses FROM feedback_link WHERE token_hash=?`, hash).Scan(&receiptID, &exp, &uses); err != nil {
		return "", 0, 0, false
	}
	return receiptID, exp, uses, true
}

func (s *Store) useFeedbackLink(hash string) {
	s.db.Exec(`UPDATE feedback_link SET uses=uses+1 WHERE token_hash=?`, hash)
}
