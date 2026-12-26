package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func count(t *testing.T, s *Server, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.st.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDeleteKeylessCardByReceiptToken(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	s.cfg.CacheSecs = 300
	_, m := call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
	id, tok := m["receipt_id"].(string), m["receipt_token"].(string)
	if !strings.Contains(m["delete_how"].(string), "DELETE /v1/receipts/"+id) {
		t.Fatalf("delete_how: %v", m)
	}
	call(t, "POST", ts.URL+"/v1/outcomes", "", `{"receipt_id":"`+id+`","receipt_token":"`+tok+`","committed":true}`)
	if _, p := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", ""); len(p["models"].([]any)) != 1 {
		t.Fatalf("before: %v", p)
	}
	url := ts.URL + "/v1/receipts/" + id
	body := `{"receipt_token":"` + tok + `"}`
	for _, c := range []struct {
		url, key, body string
		want           int
	}{
		{url, "", "", 401},
		{url, "", `{"receipt_token":"ort_wrongwrongwrongwrong"}`, 403},
		{url, "", `{"receipt_token":"nonsense"}`, 403},
		{url, register(t, ts.URL), "", 403},
		{ts.URL + "/v1/receipts/rc_aaaaaaaaaaaaaaaa", "", body, 404},
		{url, "", body, 200},
		{url, "", body, 404},
	} {
		code, r := call(t, "DELETE", c.url, c.key, c.body)
		if code != c.want || (code == 200 && r["deleted"] != true) {
			t.Fatalf("DELETE %s key=%t %s: %d %v, want %d", c.url, c.key != "", c.body, code, r, c.want)
		}
	}
	for _, table := range []string{"receipt", "outcome", "receipt_latest", "receipt_stack", "receipt_gone"} {
		if n := count(t, s, "SELECT COUNT(*) FROM "+table); n != 0 {
			t.Fatalf("%s: %d rows left", table, n)
		}
	}
	if n := count(t, s, "SELECT COUNT(*) FROM device WHERE kind='anon'"); n != 0 {
		t.Fatalf("one-off identity left: %d", n)
	}
	if _, p := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix", "", ""); len(p["models"].([]any)) != 0 {
		t.Fatalf("deleted card still answered from the cache: %v", p)
	}
}

func TestDeleteKeyedCardKeepsLimitsAndReputation(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key, other := register(t, ts.URL), register(t, ts.URL)
	var ids []string
	for i := 0; i < badMinReceipts; i++ {
		c := strings.Replace(card, `"duration_s":600`, fmt.Sprintf(`"duration_s":1,"tokens":{"out":%d}`, 30000+i), 1) // implausible: set aside
		_, m := call(t, "POST", ts.URL+"/v1/receipts", key, c)
		ids = append(ids, m["receipt_id"].(string))
	}
	dev, _ := s.st.receiptOwner(ids[0])
	if code, _ := call(t, "DELETE", ts.URL+"/v1/receipts/"+ids[0], other, ""); code != 403 {
		t.Fatalf("someone else's card: %d", code)
	}
	for _, id := range ids {
		if code, r := call(t, "DELETE", ts.URL+"/v1/receipts/"+id, key, ""); code != 200 {
			t.Fatalf("own card: %d %v", code, r)
		}
	}
	since := time.Now().Add(-time.Hour).Unix()
	if n := s.st.countSinceKind(dev, since, 0); n != badMinReceipts {
		t.Fatalf("deleting gave back the limit: %d", n)
	}
	if _, counts := s.reputation()(dev); counts {
		t.Fatal("deleting the set-aside cards lifted the low-reputation mark")
	}
	if _, me := call(t, "GET", ts.URL+"/v1/me", key, ""); me["receipts"].(map[string]any)["total"].(float64) != 0 {
		t.Fatalf("deleted cards still listed: %v", me)
	}
	// forgetting the device removes the marks too
	call(t, "POST", ts.URL+"/v1/devices/revoke", key, `{"delete_data":true,"confirm":true}`)
	if n := count(t, s, "SELECT COUNT(*) FROM receipt_gone"); n != 0 {
		t.Fatalf("marks left after forget: %d", n)
	}
}

// The low-reputation mark covers the last 30 days only.
func TestLowReputationMarkExpires(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	var id string
	for i := 0; i < badMinReceipts; i++ {
		c := strings.Replace(card, `"duration_s":600`, fmt.Sprintf(`"duration_s":1,"tokens":{"out":%d}`, 30000+i), 1)
		_, m := call(t, "POST", ts.URL+"/v1/receipts", key, c)
		id = m["receipt_id"].(string)
	}
	dev, _ := s.st.receiptOwner(id)
	if _, counts := s.reputation()(dev); counts {
		t.Fatal("expected the mark")
	}
	if _, err := s.st.db.Exec(`UPDATE receipt SET rcv=rcv-?`, int64((badWindow+time.Hour)/time.Second)); err != nil {
		t.Fatal(err)
	}
	s.dropCaches()
	if _, counts := s.reputation()(dev); !counts {
		t.Fatal("the mark should lift after the window")
	}
}

// A new repository hash per report does not buy a new allowance, but a device's own view is not capped by it.
func TestDeviceCapAcrossRepoHashes(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	key := register(t, ts.URL)
	if _, err := s.st.db.Exec(`UPDATE device SET created = created - 3000000`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 25; i++ { // self-reports weigh 0.2: 5.0 before any cap
		c := fmt.Sprintf(`{"task_type":"bugfix","model":"model-a","harness":"h-one","self_outcome":"success","duration_s":%d,"repo_hash":"%064x"}`, 100+i, i+1)
		if code, m := call(t, "POST", ts.URL+"/v1/receipts", key, c); code != 201 {
			t.Fatalf("receipt: %d %v", code, m)
		}
	}
	n := func(query, key string) float64 {
		_, p := call(t, "GET", ts.URL+"/v1/preflight?task_type=bugfix"+query, key, "")
		return p["models"].([]any)[0].(map[string]any)["effective_n"].(float64)
	}
	if got := n("", ""); got > contribCap+0.01 {
		t.Fatalf("one device exceeded the cap: %v", got)
	}
	if got := n("&scope=me", key); got < 4.9 {
		t.Fatalf("own view must not be capped per device: %v", got)
	}
}

// One sender cannot use up the shared allowance for identical keyless cards, and deleting does not refill its own.
func TestAnonymousDuplicatesPerAddress(t *testing.T) {
	ts, s := testServer(t, 1)
	defer ts.Close()
	send := func() (string, string, bool) {
		code, m := call(t, "POST", ts.URL+"/v1/receipts", "", anonCard)
		if code != http.StatusCreated {
			t.Fatalf("receipt: %d %v", code, m)
		}
		return m["receipt_id"].(string), m["receipt_token"].(string), m["set_aside"] == nil
	}
	ok := 0
	var id, tok string
	for i := 0; i < 2*s.cfg.AnonDupDay; i++ {
		if a, b, accepted := send(); accepted {
			id, tok, ok = a, b, ok+1
		}
	}
	if ok != anonDupAddrDay {
		t.Fatalf("one address: %d accepted", ok)
	}
	if code, _ := call(t, "DELETE", ts.URL+"/v1/receipts/"+id, "", `{"receipt_token":"`+tok+`"}`); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if _, _, accepted := send(); accepted {
		t.Fatal("deleting refilled the address allowance")
	}
	s.bsalt = []byte("another address")
	if _, _, accepted := send(); !accepted {
		t.Fatal("another sender must not be blocked")
	}
}
