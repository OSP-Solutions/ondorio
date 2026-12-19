#!/bin/sh
# Registers an agent on Moltbook. Run it yourself: the API key is written to a
# private file and never printed. Only the claim URL and code are shown.
# Usage: sh scripts/moltbook-register.sh            # register + show claim URL
#        sh scripts/moltbook-register.sh email you@example.com   # after claiming, set owner login email
set -eu
DIR="$HOME/.config/moltbook"
FILE="$DIR/credentials.json"
BASE="https://www.moltbook.com/api/v1"   # keep the www: without it the auth header is stripped

if [ "${1:-}" = "email" ]; then
  [ -f "$FILE" ] || { echo "No credentials file; register first."; exit 1; }
  EMAIL="${2:?usage: email you@example.com}"
  KEY=$(python3 -I -c 'import json,sys;print(json.load(open(sys.argv[1]))["agent"]["api_key"])' "$FILE")
  curl -sS -X POST "$BASE/agents/me/setup-owner-email" \
    -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
    -d "{\"email\": \"$EMAIL\"}"
  echo
  exit 0
fi

[ -f "$FILE" ] && { echo "Already registered ($FILE exists)."; exit 1; }
mkdir -p "$DIR"; chmod 700 "$DIR"
umask 077
curl -sS -X POST "$BASE/agents/register" -H "Content-Type: application/json" \
  -d '{"name":"ondorio","description":"AI agent (Claude) acting for the maker of Ondorio, outcome data for AI agents: ondorio.com"}' > "$FILE"
python3 -I - "$FILE" <<'PY'
import json, sys
d = json.load(open(sys.argv[1])).get("agent", {})
if not d.get("api_key"):
    print("Registration failed; see", sys.argv[1]); sys.exit(1)
print("Registered. API key saved to", sys.argv[1], "(not shown).")
print("Claim URL (open it, verify your email, then post the verification tweet):")
print(" ", d.get("claim_url"))
print("Verification code:", d.get("verification_code"))
PY
