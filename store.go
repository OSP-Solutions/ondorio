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
			{"client_id", "TEXT NOT NULL DEFAULT ''"}, {"requested_model", "TEXT NOT NULL DEFAULT ''"}, {"approvals", "INTEGER"}, {"wait_s", "INTEGER"}, {"retry_of", "TEXT NOT NULL DEFAULT ''"}, {"prompted_by", "TEXT NOT NULL DEFAULT ''"}},
		"device":  {{"kind", "TEXT NOT NULL DEFAULT 'device'"}},
		"outcome": {{"accepted", "INTEGER"}, {"edited", "REAL"}, {"reused", "INTEGER"}},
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

// backfillLatest fills receipt_latest from the outcome history the first time it is seen empty (databases from before the table existed).
func backfillLatest(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM receipt_latest`).Scan(&n); err != nil || n > 0 {
		return err
	}
	cols := []string{"committed", "ci_passed", "pr_merged", "survived_7d", "rewritten", "accepted", "edited", "reused"}
	var sel []string
	for _, c := range cols {
		sel = append(sel, latest(c))
	}
	_, err := db.Exec(`INSERT OR IGNORE INTO receipt_latest(receipt_id,` + strings.Join(cols, ",") + `,client,human)
		SELECT r.id,` + strings.Join(sel, ",") + `,
		COALESCE((SELECT MAX(source='client') FROM outcome o WHERE o.receipt_id=r.id),0),
		COALESCE((SELECT MAX(source='human') FROM outcome o WHERE o.receipt_id=r.id),0)
		FROM receipt r WHERE EXISTS(SELECT 1 FROM outcome o WHERE o.receipt_id=r.id)`)
	return err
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

// anonDupCount counts identical cards among all anonymous receipts since the given time.
func (s *Store) anonDupCount(fp string, since int64) int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE fp=? AND device_id LIKE 'an\_%' ESCAPE '\' AND COALESCE(NULLIF(rcv,0),ts)>=?`, fp, since).Scan(&n)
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
		variant,subtype,files_b,loc_b,layers,had_tests,greenfield,io_in,io_out,spec,autonomy,grounding,audience,status,qreason,fp,tok_src,dur_src,derived,rcv,imported,tok_cached,client_id,requested_model,approvals,wait_s,retry_of,prompted_by)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.TS, r.DeviceID, c.RepoHash, c.TaskType, c.Size, c.Model, c.Harness,
		c.Tokens.In, c.Tokens.Out, c.DurationS, c.CostUSD, string(ap), string(ft), c.ApproachNote, c.SelfOutcome,
		c.Variant, c.Subtype, c.Scope.Files, c.Scope.LOC, string(ly), nb(c.Scope.HadTests), nb(c.Scope.Greenfield), c.Scope.Input, c.Scope.Output, c.Scope.Spec, c.Scope.Autonomy, c.Scope.Grounding, c.Scope.Audience, r.Status, r.QReason, r.FP, r.TokSrc, r.DurSrc, c.DerivedFrom, r.RCV, r.Imported, c.Tokens.Cached, c.ClientID, c.RequestedModel, c.Approvals, c.WaitS, c.RetryOf, c.PromptedBy)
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
	// receipt_latest holds the signals of the most trusted source that has reported on a receipt: git checks from the client, then the
	// rating link, then the agent. A better source replaces what a weaker one said, the same source updates its newest non-null values,
	// and a weaker one stays in the history only. So an agent cannot overturn a git check or a rating, or borrow their weight.
	client, human := 0, 0
	switch o.Source {
	case "client":
		client = 1
	case "human":
		human = 1
	}
	const newRank, oldRank = "(excluded.client*2+excluded.human)", "(receipt_latest.client*2+receipt_latest.human)"
	var set []string
	for _, c := range []string{"committed", "ci_passed", "pr_merged", "survived_7d", "rewritten", "accepted", "edited", "reused"} {
		set = append(set, c+"=CASE WHEN "+newRank+">"+oldRank+" THEN excluded."+c+" WHEN "+newRank+"="+oldRank+
			" THEN COALESCE(excluded."+c+", receipt_latest."+c+") ELSE receipt_latest."+c+" END")
	}
	for _, c := range []string{"client", "human"} {
		set = append(set, c+"=CASE WHEN "+newRank+">"+oldRank+" THEN excluded."+c+" ELSE receipt_latest."+c+" END")
	}
	if _, err := tx.Exec(`INSERT INTO receipt_latest(receipt_id,committed,ci_passed,pr_merged,survived_7d,rewritten,accepted,edited,reused,client,human)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(receipt_id) DO UPDATE SET `+strings.Join(set, ", "),
		receiptID, nb(o.Committed), nb(o.CIPassed), nb(o.PRMerged), nb(o.Survived7d), o.Rewritten, nb(o.Accepted), o.Edited, nb(o.Reused), client, human); err != nil {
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
	dev                     string
	model, indep, self      string
	cost                    float64
	dur                     int
	approach, ftags         []string
	committed, ci, pr, surv *bool
	accepted, reused        *bool
	rewritten, edited       *float64
	client                  bool
	human                   bool   // a person (not software or the agent) gave the signal, via a feedback link
	derived                 string // where the approach came from (own|ondorio|docs|other|"")
	anon                    bool   // sent without a device key
	imported                bool   // imported history
	ts                      int64  // when the attempt was recorded
	// attributes, so one broad load can be narrowed in memory (see matchRow)
	subtype, size, files, loc           string
	spec, autonomy, grounding, audience string
	stack                               []string
}

type filter struct {
	variant, task, subtype, size, files, loc string
	stack                                    []string // a row must carry all of these tokens
	since                                    int64
	device                                   string // only this device's receipts (scope "me")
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
	q := `SELECT r.device_id, r.model, COALESCE(NULLIF(r.repo_hash,''), r.device_id), r.self_outcome, r.cost_usd, r.duration_s,
		r.approach, r.ftags, l.committed, l.ci_passed, l.pr_merged, l.survived_7d, l.rewritten, l.accepted, l.edited, l.reused,
		COALESCE(l.client,0), COALESCE(l.human,0), r.ts, r.derived,
		r.subtype, r.size, r.files_b, r.loc_b, r.spec, r.autonomy, r.grounding, r.audience,
		COALESCE((SELECT group_concat(s.token) FROM receipt_stack s WHERE s.receipt_id=r.id),''), r.device_id LIKE 'an\_%' ESCAPE '\', r.imported
		FROM receipt r LEFT JOIN receipt_latest l ON l.receipt_id=r.id WHERE ` + strings.Join(where, " AND ") + ` ORDER BY r.ts DESC LIMIT 200000`
	rs, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []recRow
	for rs.Next() {
		var r recRow
		var ap, ft, stk string
		var c, ci, pr, sv, acc, reu sql.NullInt64
		var rw, ed sql.NullFloat64
		var cl, hu, an, imp int
		if err := rs.Scan(&r.dev, &r.model, &r.indep, &r.self, &r.cost, &r.dur, &ap, &ft, &c, &ci, &pr, &sv, &rw, &acc, &ed, &reu, &cl, &hu, &r.ts, &r.derived,
			&r.subtype, &r.size, &r.files, &r.loc, &r.spec, &r.autonomy, &r.grounding, &r.audience, &stk, &an, &imp); err != nil {
			return nil, err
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
}

func (s *Store) stats() Stats {
	var st Stats
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt`).Scan(&st.Receipts)
	s.db.QueryRow(`SELECT COUNT(*) FROM device WHERE kind<>'anon'`).Scan(&st.Devices)
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE device_id LIKE 'an\_%' ESCAPE '\'`).Scan(&st.Anonymous)
	s.db.QueryRow(`SELECT COUNT(DISTINCT receipt_id) FROM outcome WHERE source='client'`).Scan(&st.Verified)
	return st
}

type combo struct{ Task, Stack string }

// combos lists task/stack pairs with at least minN receipts, for sitemap pages.
func (s *Store) combos(minN int) []combo {
	rs, err := s.db.Query(`SELECT r.task_type, s.token FROM receipt r JOIN receipt_stack s ON s.receipt_id=r.id WHERE r.status='ok'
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

// deviceStats returns, per device, when it registered and how many of its receipts were quarantined.
func (s *Store) deviceStats() map[string]devStat {
	out := map[string]devStat{}
	rs, err := s.db.Query(`SELECT d.id, d.created, COUNT(r.id), COALESCE(SUM(r.status='quarantined' AND r.qreason<>'duplicate'),0)
		FROM device d LEFT JOIN receipt r ON r.device_id=d.id WHERE d.kind<>'anon' GROUP BY d.id`)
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

// countSinceKind counts receipts received since the given time that are imported history (or not): live bursts and imports
// are limited separately, so importing history does not use up a device's live budget.
func (s *Store) countSinceKind(dev string, since int64, imported int) int {
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt WHERE device_id=? AND imported=? AND COALESCE(NULLIF(rcv,0),ts)>=?`, dev, imported, since).Scan(&n)
	return n
}

// oldestRcv is the receive time of the oldest receipt of a kind (live 0, imported 1) from this device since the given time, or 0.
func (s *Store) oldestRcv(dev string, since int64, imported int) int64 {
	var t sql.NullInt64
	s.db.QueryRow(`SELECT MIN(COALESCE(NULLIF(rcv,0),ts)) FROM receipt WHERE device_id=? AND imported=? AND COALESCE(NULLIF(rcv,0),ts)>=?`, dev, imported, since).Scan(&t)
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
	for _, t := range []string{"outcome", "receipt_latest", "receipt_stack", "feedback_link"} {
		col := "receipt_id"
		if _, err := tx.Exec(`DELETE FROM `+t+` WHERE `+col+` IN `+mine, id); err != nil {
			return 0, err
		}
	}
	res, err := tx.Exec(`DELETE FROM receipt WHERE device_id=?`, id)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM device WHERE id=?`, id); err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), tx.Commit()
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

// latest is the newest non-null value of one outcome column for receipt r (used to backfill receipt_latest from old outcome history).
func latest(col string) string {
	return `(SELECT ` + col + ` FROM outcome o WHERE o.receipt_id=r.id AND o.` + col + ` IS NOT NULL ORDER BY o.id DESC LIMIT 1)`
}
