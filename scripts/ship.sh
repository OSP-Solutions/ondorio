#!/usr/bin/env bash
# One entry point for everything repetitive. Usage: scripts/ship.sh <test|bump X.Y.Z|deploy|publish|check>
#   test      Go tests (in Docker) + client tests
#   bump V    set the version everywhere, regenerate pages, run tests
#   deploy    back up the data volume, build amd64 image, ship it, restart, verify live
#   publish   print the two commands only you can run (npm login/OTP, registry login)
#   check     compare live versions: server, npm, registry
# Deploy host and key live in .deploy.env (gitignored): HOST=ubuntu@<ip>  KEY=~/.ssh/<key>.pem
set -euo pipefail
cd "$(dirname "$0")/.."
cmd="${1:-}"; [ $# -gt 0 ] && shift

test_all() {
  docker run --rm -v "$PWD":/src -w /src golang:1.26-alpine sh -c 'gofmt -l *.go; go vet ./... && go test ./... 2>&1 | tail -5'
  (cd client && npm test 2>&1 | grep -E "^ℹ (pass|fail)")
  python3 scripts/check-plugin.py || true
}

case "$cmd" in
  test) test_all ;;
  bump)
    V="${1:?usage: ship.sh bump X.Y.Z}"
    python3 - "$V" <<'PY'
import json,re,sys
v=sys.argv[1]
def j(p,f):
    d=json.load(open(p)); f(d); open(p,'w').write(json.dumps(d,indent=2,ensure_ascii=False)+"\n")
j('client/package.json',lambda d:d.__setitem__('version',v))
j('plugins/ondorio/.claude-plugin/plugin.json',lambda d:d.__setitem__('version',v))
j('site/openapi.json',lambda d:d['info'].__setitem__('version',v))
t=open('site/.well-known/mcp.json').read(); open('site/.well-known/mcp.json','w').write(re.sub(r'("version": ")[^"]+',r'\g<1>'+v,t,1))
t=open('site/.well-known/mcp/server-card.json').read(); open('site/.well-known/mcp/server-card.json','w').write(re.sub(r'("version": ")[^"]+',r'\g<1>'+v,t,1))
def reg(d):
    d['version']=v
    for p in d.get('packages',[]): p['version']=v
j('registry/server.json',reg)
s=open('main.go').read(); s=re.sub(r'const version = "[^"]+"','const version = "%s"'%v,s); open('main.go','w').write(s)
PY
    python3 scripts/gen_pages.py >/dev/null
    test_all ;;
  deploy)
    source .deploy.env
    docker buildx build --platform linux/amd64 -t ondorio:prod --load . | tail -1
    ssh -i "$KEY" "$HOST" 'mkdir -p ~/backups && docker run --rm -v ondorio_ondorio-data:/d -v ~/backups:/b alpine tar czf /b/ondorio-$(date +%F-%H%M).tgz -C /d .'
    docker save ondorio:prod | gzip | ssh -i "$KEY" "$HOST" 'gunzip | docker load'
    ssh -i "$KEY" "$HOST" 'cd /home/ubuntu/ondorio && docker compose -p ondorio up -d' 2>&1 | tail -2
    sleep 5
    for u in healthz state connect start docs openapi.json; do printf '%s ' "$u"; curl -s -o /dev/null -w '%{http_code}\n' "https://ondorio.com/$u"; done
    printf 'askcelesta '; curl -s -o /dev/null -w '%{http_code}\n' https://askcelesta.com
    "$0" check ;;
  publish)
    echo "Run these yourself (npm login/OTP and registry key are yours):"
    echo "  cd $PWD/client && npm publish"
    echo "  npm view ondorio version        # repeat until it shows the new version"
    echo "  cd $PWD/registry && mcp-publisher login http --domain ondorio.com --private-key \"\$(cat ~/.config/ondorio-registry/private-key.hex)\" && mcp-publisher publish" ;;
  check)
    echo "repo   $(python3 -c "import json;print(json.load(open('client/package.json'))['version'])")"
    echo "server $(curl -s --retry 3 --retry-all-errors -m 15 https://ondorio.com/.well-known/mcp.json | python3 -c "import json,sys;print(json.load(sys.stdin)['version'])")"
    echo "npm    $(npm view ondorio version 2>/dev/null)"
    echo "registry $(curl -s --retry 3 --retry-all-errors -m 15 'https://registry.modelcontextprotocol.io/v0/servers?search=com.ondorio/ondorio' | python3 -c "
import json,sys
for s in json.load(sys.stdin).get('servers',[]):
    if s.get('_meta',{}).get('io.modelcontextprotocol.registry/official',{}).get('isLatest'): print(s['server']['version'])") (latest)" ;;
  *) sed -n 2,9p "$0"; exit 1 ;;
esac
