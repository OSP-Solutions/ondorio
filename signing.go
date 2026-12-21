package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Signed responses: preflight, leaderboard, taxonomy and classify answers carry an Ed25519 signature so a
// client can tell they came from Ondorio and were not altered or swapped in transit or by a cache.
//
//	X-Ondorio-Signature: v1; kid=<key id>; ts=<unix seconds>; sig=<base64url>
//	signed message = "ondorio-v1\n" + ts + "\n" + request URI + "\n" + response body
//
// The public key is published at /.well-known/ondorio-keys.json. The private seed lives in the data volume.

type signer struct {
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
	kid  string
}

func loadSigner(dbPath string) (*signer, error) {
	path := filepath.Join(filepath.Dir(dbPath), "signing.key")
	var seed []byte
	if b, err := os.ReadFile(path); err == nil {
		seed, _ = hex.DecodeString(strings.TrimSpace(string(b)))
	}
	if len(seed) != ed25519.SeedSize {
		seed = make([]byte, ed25519.SeedSize)
		rand.Read(seed)
		if err := os.WriteFile(path, []byte(hex.EncodeToString(seed)+"\n"), 0o600); err != nil {
			return nil, err
		}
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	h := sha256.Sum256(pub)
	return &signer{priv: priv, pub: pub, kid: hex.EncodeToString(h[:6])}, nil
}

func signingMessage(ts, uri string, body []byte) []byte {
	return []byte("ondorio-v1\n" + ts + "\n" + uri + "\n" + string(body))
}

func (sg *signer) header(uri string, body []byte) string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := ed25519.Sign(sg.priv, signingMessage(ts, uri, body))
	return "v1; kid=" + sg.kid + "; ts=" + ts + "; sig=" + base64.RawURLEncoding.EncodeToString(sig)
}

// writeSigned writes a JSON answer and signs it (when signing is available).
func (s *Server) writeSigned(w http.ResponseWriter, r *http.Request, code int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		writeErr(w, &apiErr{Code: 500, Msg: "encoding failed"})
		return
	}
	body = append(body, '\n')
	if s.sign != nil {
		w.Header().Set("X-Ondorio-Signature", s.sign.header(r.URL.RequestURI(), body))
		w.Header().Add("Access-Control-Expose-Headers", "X-Ondorio-Signature")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(body)
}

func (s *Server) hKeys(w http.ResponseWriter, r *http.Request) {
	if s.sign == nil {
		writeJSON(w, 200, map[string]any{"keys": []any{}})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, 200, map[string]any{"keys": []map[string]string{{
		"kid": s.sign.kid, "alg": "Ed25519", "public_key": base64.RawURLEncoding.EncodeToString(s.sign.pub), "use": "response-signing",
	}}, "signature_header": "X-Ondorio-Signature", "message": "\"ondorio-v1\\n\" + ts + \"\\n\" + request URI + \"\\n\" + response body"})
}
