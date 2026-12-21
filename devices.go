package main

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
)

// Device key lifecycle. A key is the only credential a contributor has, so it must be replaceable (rotate), retirable (revoke) and the
// data behind it must be deletable (forget). All three need the current key and touch nothing but that device.

type revokeReq struct {
	DeleteData bool `json:"delete_data"` // also delete every receipt and outcome the device contributed
	Confirm    bool `json:"confirm"`     // required with delete_data: deletion cannot be undone
}

func (s *Server) hRotate(w http.ResponseWriter, r *http.Request) {
	dev, e := s.auth(bearer(r))
	if e != nil {
		writeErr(w, e)
		return
	}
	b := make([]byte, 24)
	rand.Read(b)
	key := "odk_" + base64.RawURLEncoding.EncodeToString(b)
	if err := s.st.rotateDevice(dev, hashKey(key)); err != nil {
		writeErr(w, &apiErr{Code: 500, Msg: "could not rotate"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, envelope("ondorio.device", map[string]any{"device_key": key, "device_id": dev,
		"note": "The old key no longer works. Store the new key privately; it is shown once. Receipts keep their device id, so nothing is lost."}))
}

func (s *Server) hRevoke(w http.ResponseWriter, r *http.Request) {
	dev, e := s.auth(bearer(r))
	if e != nil {
		writeErr(w, e)
		return
	}
	var q revokeReq
	if r.ContentLength != 0 {
		if e := decode(r, &q); e != nil {
			writeErr(w, e)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	if q.DeleteData {
		if !q.Confirm {
			writeErr(w, bad(`deleting data cannot be undone: send {"delete_data":true,"confirm":true}`))
			return
		}
		n, err := s.st.forgetDevice(dev)
		if err != nil {
			writeErr(w, &apiErr{Code: 500, Msg: "could not delete"})
			return
		}
		s.cmu.Lock() // results computed from this data must not outlive it in the cache
		s.cache = map[string]cacheEnt{}
		s.cmu.Unlock()
		writeJSON(w, 200, envelope("ondorio.device", map[string]any{"revoked": true, "deleted_receipts": n,
			"note": "The key is revoked and every receipt and outcome from this device is deleted. Published results update within about a minute."}))
		return
	}
	if err := s.st.revokeDevice(dev); err != nil {
		writeErr(w, &apiErr{Code: 500, Msg: "could not revoke"})
		return
	}
	writeJSON(w, 200, envelope("ondorio.device", map[string]any{"revoked": true, "deleted_receipts": 0,
		"note": "The key no longer works. Existing receipts stay and still count; to delete them, send delete_data and confirm before revoking."}))
}
