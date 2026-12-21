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
			{"spec", "TEXT NOT NULL DEFAULT ''"}, {"autonomy", "TEXT NOT NULL DEFAULT ''"}, {"grounding", "TEXT NOT NULL DEFAULT ''"}, {"audience", "TEXT NOT NULL DEFAULT ''"}, {"tok_src", "TEXT NOT NULL DEFAULT ''"}, {"dur_src", "TEXT NOT NULL DEFAULT ''"}, {"derived", "TEXT NOT NULL DEFAULT ''"}, {"rcv", "INTEGER NOT NULL DEFAULT 0"}, {"imported", "INTEGER NOT NULL DEFAULT 0"}},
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
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS receipt_cls ON receipt(variant, task_type, subtype, ts)`)
	return err
}

func (s *Store) createDevice(id, keyHash string, ts int64) error {
	_, err := s.db.Exec(`INSERT INTO device(id,key_hash,created) VALUES(?,?,?)`, id, keyHash, ts)
	return err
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
		variant,subtype,files_b,loc_b,layers,had_tests,greenfield,io_in,io_out,spec,autonomy,grounding,audience,status,qreason,fp,tok_src,dur_src,derived,rcv,imported)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.TS, r.DeviceID, c.RepoHash, c.TaskType, c.Size, c.Model, c.Harness,
		c.Tokens.In, c.Tokens.Out, c.DurationS, c.CostUSD, string(ap), string(ft), c.ApproachNote, c.SelfOutcome,
		c.Variant, c.Subtype, c.Scope.Files, c.Scope.LOC, string(ly), nb(c.Scope.HadTests), nb(c.Scope.Greenfield), c.Scope.Input, c.Scope.Output, c.Scope.Spec, c.Scope.Autonomy, c.Scope.Grounding, c.Scope.Audience, r.Status, r.QReason, r.FP, r.TokSrc, r.DurSrc, c.DerivedFrom, r.RCV, r.Imported)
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

func (s *Store) receiptOwner(id string) (string, bool) {
	var d string
	if err := s.db.QueryRow(`SELECT device_id FROM receipt WHERE id=?`, id).Scan(&d); err != nil {
		return "", false
	}
	return d, true
}

func (s *Store) insertOutcome(receiptID string, ts int64, o *OutcomeReq) error {
	_, err := s.db.Exec(`INSERT INTO outcome(receipt_id,ts,source,committed,ci_passed,pr_merged,survived_7d,rewritten,accepted,edited,reused)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, receiptID, ts, o.Source, nb(o.Committed), nb(o.CIPassed), nb(o.PRMerged), nb(o.Survived7d), o.Rewritten,
		nb(o.Accepted), o.Edited, nb(o.Reused))
	return err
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

// recRow is one receipt with its latest outcome signals.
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
	derived                 string // where the approach came from (own|ondorio|docs|other|"")
	ts                      int64  // when the attempt was recorded
}

func latest(col string) string {
	return `(SELECT ` + col + ` FROM outcome o WHERE o.receipt_id=r.id AND o.` + col + ` IS NOT NULL ORDER BY o.id DESC LIMIT 1)`
}

type filter struct {
	variant, task, subtype, size, files, loc string
	stack                                    []string
	since                                    int64
	Ctx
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
	if len(f.stack) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(f.stack)), ",")
		where = append(where, "EXISTS(SELECT 1 FROM receipt_stack s WHERE s.receipt_id=r.id AND s.token IN ("+ph+"))")
		for _, t := range f.stack {
			args = append(args, t)
		}
	}
	if f.since > 0 {
		where = append(where, "r.ts>=?")
		args = append(args, f.since)
	}
	q := `SELECT r.device_id, r.model, COALESCE(NULLIF(r.repo_hash,''), r.device_id), r.self_outcome, r.cost_usd, r.duration_s,
		r.approach, r.ftags, ` + latest("committed") + `, ` + latest("ci_passed") + `, ` + latest("pr_merged") + `, ` +
		latest("survived_7d") + `, ` + latest("rewritten") + `, ` + latest("accepted") + `, ` + latest("edited") + `, ` + latest("reused") + `,
		COALESCE((SELECT MAX(source='client') FROM outcome o WHERE o.receipt_id=r.id),0), r.ts, r.derived
		FROM receipt r WHERE ` + strings.Join(where, " AND ") + ` ORDER BY r.ts DESC LIMIT 200000`
	rs, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []recRow
	for rs.Next() {
		var r recRow
		var ap, ft string
		var c, ci, pr, sv, acc, reu sql.NullInt64
		var rw, ed sql.NullFloat64
		var cl int
		if err := rs.Scan(&r.dev, &r.model, &r.indep, &r.self, &r.cost, &r.dur, &ap, &ft, &c, &ci, &pr, &sv, &rw, &acc, &ed, &reu, &cl, &r.ts, &r.derived); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(ap), &r.approach)
		json.Unmarshal([]byte(ft), &r.ftags)
		r.committed, r.ci, r.pr, r.surv = nbool(c), nbool(ci), nbool(pr), nbool(sv)
		r.accepted, r.reused = nbool(acc), nbool(reu)
		if rw.Valid {
			r.rewritten = &rw.Float64
		}
		if ed.Valid {
			r.edited = &ed.Float64
		}
		r.client = cl == 1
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
	Receipts int `json:"receipts"`
	Devices  int `json:"devices"`
	Verified int `json:"receipts_with_verified_outcome"`
}

func (s *Store) stats() Stats {
	var st Stats
	s.db.QueryRow(`SELECT COUNT(*) FROM receipt`).Scan(&st.Receipts)
	s.db.QueryRow(`SELECT COUNT(*) FROM device`).Scan(&st.Devices)
	s.db.QueryRow(`SELECT COUNT(DISTINCT receipt_id) FROM outcome WHERE source='client'`).Scan(&st.Verified)
	return st
}

type combo struct{ Task, Stack string }

// combos lists task/stack pairs with at least minN receipts, for sitemap pages.
func (s *Store) combos(minN int) []combo {
	rs, err := s.db.Query(`SELECT r.task_type, s.token FROM receipt r JOIN receipt_stack s ON s.receipt_id=r.id
		GROUP BY r.task_type, s.token HAVING MIN(COUNT(DISTINCT COALESCE(NULLIF(r.repo_hash,''), r.device_id)), COUNT(DISTINCT r.device_id))>=? LIMIT 2000`, minN)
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
			` HAVING MIN(COUNT(DISTINCT COALESCE(NULLIF(r.repo_hash,''), r.device_id)), COUNT(DISTINCT r.device_id))>=? LIMIT 2000`, minN)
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
	rs, err := s.db.Query(`SELECT d.id, d.created, COUNT(r.id), COALESCE(SUM(r.status='quarantined'),0)
		FROM device d LEFT JOIN receipt r ON r.device_id=d.id GROUP BY d.id`)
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
