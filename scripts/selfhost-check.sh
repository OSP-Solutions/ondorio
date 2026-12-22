#!/usr/bin/env bash
# Smoke test for a self-hosted server: builds it, sends one anonymous card, reads the answer back at n=1, reports an outcome by token.
# Usage: scripts/selfhost-check.sh   (needs docker; uses port 18080 and removes everything afterwards)
set -euo pipefail
cd "$(dirname "$0")/.."
export ONDORIO_PORT=18080 ONDORIO_ORIGIN=http://localhost:18080
P=ondorio-selfhost-check
trap 'docker compose -p $P down -v >/dev/null 2>&1 || true' EXIT
docker compose -p $P up --build -d >/dev/null
for i in $(seq 1 30); do curl -fsS localhost:18080/healthz >/dev/null 2>&1 && break; sleep 1; done
R=$(curl -fsS -X POST localhost:18080/v1/receipts -H 'content-type: application/json' -d '{"task_type":"bugfix","model":"check-model","harness":"selfhost-check","self_outcome":"success"}')
ID=$(echo "$R" | python3 -c 'import sys,json;print(json.load(sys.stdin)["receipt_id"])')
TOK=$(echo "$R" | python3 -c 'import sys,json;print(json.load(sys.stdin)["receipt_token"])')
curl -fsS "localhost:18080/v1/preflight?task_type=bugfix" | python3 -c 'import sys,json;d=json.load(sys.stdin);m=d["models"][0];assert m["n"]==1 and d["confidence"]=="single_report",d;print("answer at n=1: ok")'
curl -fsS -X POST localhost:18080/v1/outcomes -H 'content-type: application/json' -d "{\"receipt_id\":\"$ID\",\"receipt_token\":\"$TOK\",\"committed\":true}" >/dev/null && echo "outcome by token: ok"
curl -fsS localhost:18080/sitemap.xml | grep -q 'http://localhost:18080' && echo "origin rewritten: ok"
docker compose -p $P logs 2>&1 | grep -q 'admin token' && echo "admin token generated: ok"
echo "self-host check passed"
