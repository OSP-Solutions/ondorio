package main

import (
	"strings"
	"testing"
	"time"
)

// Imported history has its own daily cap, so a big import never blocks reporting today's work; a full cap says when it reopens.
func TestImportedHistoryDoesNotBlockLiveReceipts(t *testing.T) {
	ts, s := testServer(t, 3)
	defer ts.Close()
	dev, ok := s.st.deviceByHash(hashKey(register(t, ts.URL)))
	if !ok {
		t.Fatal("no device")
	}
	mk := func(occurred string) *Card {
		c := &Card{}
		if e := strictJSON([]byte(codeCard("extract-or-split", "2-3", "100-399", "model-a")), c); e != nil {
			t.Fatal(e)
		}
		c.OccurredAt = occurred
		return c
	}
	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	for i := 0; i < dailyLive+1; i++ { // more imported receipts than the live cap
		if _, e := s.doReceipt(dev, mk(old)); e != nil {
			t.Fatalf("import %d refused: %v", i, e)
		}
	}
	if _, e := s.doReceipt(dev, mk("")); e != nil {
		t.Fatalf("a live receipt must not be blocked by imported history: %v", e)
	}
	// the live cap still holds, and the error says when it reopens
	for i := 0; i < dailyLive; i++ {
		s.st.db.Exec(`INSERT INTO receipt(id,ts,rcv,device_id,task_type,size,model,harness,approach,ftags,self_outcome,imported,status) VALUES(?,?,?,?,?,?,?,?,?,?,?,0,'ok')`,
			"rc_fill"+strings.Repeat("x", 3)+time.Now().Format("150405.000000000")+string(rune('a'+i%26))+string(rune('a'+i/26)), time.Now().Unix(), time.Now().Unix(), dev, "bugfix", "S", "m", "h", "", "", "success")
	}
	_, e := s.doReceipt(dev, mk(""))
	if e == nil || e.Code != 429 || !strings.Contains(e.Msg, "daily receipt limit reached") || !strings.Contains(e.Msg, "minutes") || e.RetryAfter < 3600 {
		t.Fatalf("live cap: %+v", e)
	}
}

// A preflight with no results says how close the kind of work is to one (counts only), so Try it can show progress instead of a dead end.
func TestPreflightNoDataShowsProgress(t *testing.T) {
	ts, _ := testServer(t, 3)
	defer ts.Close()
	post(t, ts.URL+"/v1/receipts", register(t, ts.URL), codeCard("extract-or-split", "2-3", "100-399", "model-a"))
	_, m := call(t, "GET", ts.URL+"/v1/preflight?variant=code&task_type=refactor", "", "")
	pr, _ := m["progress"].(map[string]any)
	if m["confidence"] != "none" || pr["contributors"].(float64) != 1 || pr["needed"].(float64) != 3 {
		t.Fatalf("preflight: %v", m)
	}
}
