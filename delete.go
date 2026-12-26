package main

import (
	"bytes"
	"io"
	"net/http"
	"strings"
)

// DELETE /v1/receipts/{id} removes one card with its outcomes. There is no edit: to correct a card, delete it and send it again.
// The sender proves it is theirs the same way as for reporting an outcome: the device key, or a keyless card's receipt_token.

type deleteReq struct {
	ReceiptToken string `json:"receipt_token"`
}

// deleteHow is the line a receipt response carries so the sender knows how to take the card back.
func deleteHow(id string, anon bool) string {
	with := "your device key"
	if anon {
		with = `JSON {"receipt_token":"<the token in this answer>"}`
	}
	return "DELETE /v1/receipts/" + id + " with " + with + " removes this card (npm client: `ondorio delete " + id + " --yes`, which uses the key or saved token); to correct it, delete it and send it again"
}

// dropCaches forgets computed answers and reputations, so deleted data does not outlive its deletion in them.
func (s *Server) dropCaches() {
	s.cmu.Lock()
	s.cache = map[string]cacheEnt{}
	s.cmu.Unlock()
	s.rep.mu.Lock()
	s.rep.val = nil
	s.rep.mu.Unlock()
}

func (s *Server) hDeleteReceipt(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err != nil {
		writeErr(w, bad("body too large or unreadable (max 4 KB)"))
		return
	}
	var q deleteReq
	if len(bytes.TrimSpace(body)) > 0 {
		if _, e := lenientJSON(body, &q); e != nil {
			writeErr(w, e)
			return
		}
	}
	id, key := r.PathValue("id"), bearer(r)
	var dev string
	if key != "" || q.ReceiptToken == "" { // as for outcomes, a device key takes precedence over a token
		var e *apiErr
		if dev, e = s.auth(key); e != nil {
			writeErr(w, e)
			return
		}
	}
	owner, ok := s.st.receiptOwner(id)
	if !ok {
		writeErr(w, &apiErr{Code: 404, Msg: "receipt not found"})
		return
	}
	if dev == "" {
		if strings.HasPrefix(q.ReceiptToken, "ort_") && len(q.ReceiptToken) <= 60 {
			dev, _ = s.st.deviceByReceiptToken(id, hashKey(q.ReceiptToken))
		}
		if dev == "" {
			writeErr(w, &apiErr{Code: 403, Msg: "receipt_token does not match this receipt"})
			return
		}
	}
	if owner != dev {
		writeErr(w, &apiErr{Code: 403, Msg: "receipt belongs to another device"})
		return
	}
	failed := s.st.countedFailure(id) // asked now: afterwards there is nothing left to score
	deleted, err := s.st.deleteReceipt(id)
	if err != nil {
		writeErr(w, &apiErr{Code: 500, Msg: "could not delete"})
		return
	}
	if !deleted {
		writeErr(w, &apiErr{Code: 404, Msg: "receipt not found"})
		return
	}
	// daily totals for the admin page, so deleting mostly failures shows; nothing about the card or its sender
	s.st.bump("deleted:all", 1)
	if failed {
		s.st.bump("deleted:failed", 1)
	}
	s.dropCaches()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, envelope("ondorio.receipt_deleted", map[string]any{"deleted": true, "receipt_id": id}))
}
