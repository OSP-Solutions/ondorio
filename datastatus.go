package main

// What every lookup says about its own data: how much there is, what it rests on, and whether it can tell models apart. Counts,
// shares and one of a few fixed sentences; nothing a contributor wrote.

// earlyStatement is the one sentence pages use for people. scripts/gen_pages.py carries the same text (a test compares them).
const earlyStatement = "Ondorio is early. Many kinds of work have few reports or none. Every figure shows how many reports and senders it rests on; until there are enough to compare, treat community figures as hints."

const (
	noteNone    = "No reports for this kind of work yet."
	noteFew     = "Few reports. A hint, not evidence that one model is better."
	noteNotYet  = "Not enough to compare models. Treat the figures as hints."
	noteCompare = "At least two models have enough reports to compare. Check the counts and intervals."
	noteOneMost = " Most of these reports come from one sender."
)

// publicCounts are the figures /state, /v1/stats and every lookup share, so they cannot disagree.
type publicCounts struct {
	Recorded, Live, Imported, Verified, Keyed, TaskTypes, Weighted int
}

func (s *Store) publicCounts() (c publicCounts) {
	q := func(dst *int, sql string) { s.db.QueryRow(sql).Scan(dst) }
	q(&c.Recorded, `SELECT COUNT(*) FROM receipt WHERE status='ok'`)
	q(&c.Live, `SELECT COUNT(*) FROM receipt WHERE status='ok' AND imported=0`)
	q(&c.Imported, `SELECT COUNT(*) FROM receipt WHERE status='ok' AND imported=1`)
	q(&c.Verified, `SELECT COUNT(DISTINCT o.receipt_id) FROM outcome o JOIN receipt r ON r.id=o.receipt_id WHERE o.source='client' AND r.status='ok'`)
	q(&c.Keyed, `SELECT COUNT(DISTINCT device_id) FROM receipt WHERE status='ok' AND device_id NOT LIKE 'an\_%' ESCAPE '\'`)
	q(&c.TaskTypes, `SELECT COUNT(*) FROM (SELECT 1 FROM receipt WHERE status='ok' GROUP BY variant, task_type)`)
	// receipts that carry weight in results: reported live with a known outcome, or backed by a client-checked (git) outcome
	q(&c.Weighted, `SELECT COUNT(*) FROM receipt r WHERE r.status='ok' AND ((r.imported=0 AND r.self_outcome<>'unknown') OR EXISTS(SELECT 1 FROM outcome o WHERE o.receipt_id=r.id AND o.source='client'))`)
	return c
}

type networkStatus struct {
	Reports         int `json:"reports"`
	GitChecked      int `json:"git_checked"`
	KeyedSenders    int `json:"keyed_senders"`
	TaskTypesListed int `json:"task_types_listed"`
	TaskTypes       int `json:"task_types"`
}

// network is the size of the whole dataset. It must not be called from doLeaderboard, which publishedCells itself calls.
func (s *Server) network() networkStatus {
	v, _ := s.cached("network", func() (any, *apiErr) {
		c := s.st.publicCounts()
		tasks, _ := s.publishedCells()
		return networkStatus{Reports: c.Recorded, GitChecked: c.Verified, KeyedSenders: c.Keyed, TaskTypesListed: len(tasks), TaskTypes: c.TaskTypes}, nil
	})
	n, _ := v.(networkStatus)
	return n
}

// stage is "early" while fewer than half of the task types with reports have enough contributors to be listed.
func (n networkStatus) stage() string {
	if n.TaskTypes == 0 || n.TaskTypesListed*2 < n.TaskTypes {
		return "early"
	}
	return "growing"
}

type dataStatus struct {
	Stage          string   `json:"stage"`
	Basis          []string `json:"basis"` // what the answer rests on: community, your_history; empty when nothing
	Reports        int      `json:"reports"`
	Senders        int      `json:"senders"`
	GitChecked     int      `json:"git_checked"`
	Imported       int      `json:"imported"`
	UnknownOutcome int      `json:"unknown_outcome"`
	// share of the reports that came from the one device key that sent most; keyless cards cannot be told apart and are not in it
	LargestSenderShare float64       `json:"largest_sender_share"`
	CanCompareModels   bool          `json:"can_compare_models"`
	Network            networkStatus `json:"network"`
	Note               string        `json:"note"`
}

// status describes the rows behind an answer. ownOnly is scope=me: the caller's own reports, so one sender by definition.
func (s *Server) status(rows []recRow, a Agg, ownOnly bool) dataStatus {
	net := s.network()
	d := dataStatus{Stage: net.stage(), Basis: []string{}, Reports: a.Receipts, Senders: a.Senders, GitChecked: a.Verified, Network: net, Note: noteNone}
	if len(rows) == 0 || a.Receipts == 0 {
		return d
	}
	d.Basis = []string{"community"}
	if ownOnly {
		d.Basis = []string{"your_history"}
	}
	byKey, most := map[string]int{}, 0
	for i := range rows {
		r := &rows[i]
		if r.imported {
			d.Imported++
		}
		if _, w, _ := evaluate(r); w == 0 {
			d.UnknownOutcome++
		}
		if !r.anon {
			byKey[r.dev]++
			most = max(most, byKey[r.dev])
		}
	}
	d.LargestSenderShare = r3(float64(most) / float64(len(rows)))
	comparable := 0
	for i := range a.Models {
		m := &a.Models[i]
		if m.N-m.NUnknown >= recMinReports && (ownOnly || m.senders() >= recMinSenders) {
			comparable++
		}
	}
	d.CanCompareModels = comparable >= 2
	switch {
	case d.CanCompareModels:
		d.Note = noteCompare
	case d.Reports < recMinReports || !ownOnly && d.Senders < recMinSenders:
		d.Note = noteFew
	default:
		d.Note = noteNotYet
	}
	if !ownOnly && d.Reports >= recMinReports && d.LargestSenderShare > 0.5 {
		d.Note += noteOneMost
	}
	return d
}

// ranked says whether a model's figures are enough to show a success rate and a rank: the same floor as for recommending it.
func (m ModelRow) Ranked() bool {
	return m.N-m.NUnknown >= recMinReports && m.senders() >= recMinSenders
}

// Known is the number of reports with a known outcome.
func (m ModelRow) Known() int { return m.N - m.NUnknown }
