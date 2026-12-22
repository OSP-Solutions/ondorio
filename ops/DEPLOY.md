# Deploying Ondorio (shared host with askcelesta.com): maintainer only

> This is how the public ondorio.com is run. To run your own server, see ../docs/self-hosting.md.

> Host address and SSH key path are placeholders here. The real values live in `DEPLOY.local.md` (gitignored).

Ondorio runs on the **same EC2 host as askcelesta.com** (project `astrovisual`). Only one process can own ports 80/443, so Ondorio sits **behind the Caddy that belongs to the askcelesta stack**. This file holds paths and procedure only, no secrets.

## Topology

| Item | Value |
|---|---|
| Host | `ubuntu@<HOST_IP>` (x86_64, ~3.8 GB RAM, small disk: watch usage) |
| SSH key (local machine) | `<SSH_KEY>` |
| askcelesta project | `/home/ubuntu/astrovisual`, compose project `astrovisual-prod` (frontend=Caddy on 80/443, backend, Postgres) |
| Ondorio project | `/home/ubuntu/ondorio`, compose project `ondorio`, no published ports |
| Shared Docker network | `astrovisual-prod_default` (external to the Ondorio project) |
| Routing | askcelesta's `Caddyfile` has `ondorio.com` / `www.ondorio.com` blocks -> `reverse_proxy ondorio:8080` |
| Data | named volume `ondorio_ondorio-data` (SQLite, `/data/ondorio.db`) |
| DNS | Route 53 `A` records for `ondorio.com` and `www.ondorio.com` -> `<HOST_IP>` (use an Elastic IP) |

## Rules that keep both sites alive

1. **Never publish ports 80/443 from Ondorio.** Those belong to askcelesta's Caddy.
2. The Caddyfile is baked into askcelesta's frontend image (`frontend.Dockerfile`). Any change needs `./deploy.sh prod` in `/home/ubuntu/astrovisual`. **The Ondorio blocks must stay in that repo's `Caddyfile`**, or the next askcelesta deploy silently removes Ondorio (and Caddy keeps serving only askcelesta).
3. Ondorio's container must be running and attached to `astrovisual-prod_default` before Caddy is restarted, or Caddy returns 502 for ondorio.com (askcelesta is unaffected).
4. The server is x86_64; this Mac is arm64. **Build with `--platform linux/amd64`** and ship the image; do not build on the server (disk).

## Caddy blocks (live in askcelesta's Caddyfile)

```
ondorio.com {
	encode zstd gzip
	reverse_proxy ondorio:8080
}
www.ondorio.com {
	redir https://ondorio.com{uri} permanent
}
```

## Release procedure (Ondorio update)

```bash
# local, in the ondorio repo
docker run --rm -v "$PWD":/src -w /src golang:1.26-alpine go test ./...
docker buildx build --platform linux/amd64 -t ondorio:prod --load .
docker save ondorio:prod | gzip | ssh -i <SSH_KEY> ubuntu@<HOST_IP> 'gunzip | docker load'
scp -i <SSH_KEY> ops/docker-compose.prod.yml ubuntu@<HOST_IP>:/home/ubuntu/ondorio/docker-compose.yml
ssh -i <SSH_KEY> ubuntu@<HOST_IP> 'cd /home/ubuntu/ondorio && docker compose -p ondorio up -d'
```
Caddy does not need a restart for an Ondorio-only update (it resolves `ondorio` by Docker DNS; if it was recreated, Caddy reconnects on the next request).

## Verify

```bash
curl -fsS https://ondorio.com/healthz            # ok
curl -fsS https://ondorio.com/v1/stats
curl -sI https://askcelesta.com | head -1         # askcelesta still 200
ssh -i <SSH_KEY> ubuntu@<HOST_IP> 'docker ps --format "{{.Names}} {{.Status}}"'
```

## Rollback

- Ondorio only: `docker compose -p ondorio down` (volume kept). Caddy then returns 502 for ondorio.com only.
- Caddy change: restore `Caddyfile.bak.*` in `/home/ubuntu/astrovisual`, then `./deploy.sh prod`.

## Backups

Volume snapshot (scratch image has no shell):
`docker run --rm -v ondorio_ondorio-data:/d -v $PWD:/b alpine tar czf /b/ondorio-$(date +%F).tgz -C /d .`
Or Litestream to S3-compatible storage (see `ops/docker-compose.standalone.yml` `backup` profile for a standalone host).

## Standalone host (not this setup)

`ops/docker-compose.standalone.yml` + `ops/Caddyfile` describe a dedicated host with its own Caddy. Not used on the shared EC2 box.

## Deploy log

- 2026-12-18: first deploy. Image `ondorio:prod` (amd64) loaded, container `ondorio-ondorio-1` up on `astrovisual-prod_default`, internal `/healthz` OK. Ondorio blocks appended to `/home/ubuntu/astrovisual/Caddyfile` (backup: `Caddyfile.bak.<timestamp>` next to it), Caddyfile validated, frontend recreated with `docker compose --env-file .env.prod -p astrovisual-prod up -d --no-deps frontend` (with `WWW_ADDRESS=www.askcelesta.com` exported), askcelesta.com returned 200 afterwards.
- **Pending at that time:** DNS for ondorio.com did not exist yet (NXDOMAIN), so Caddy could not obtain a certificate. Caddy retries automatically once the `A` records resolve; no restart needed.
- **Caveat:** askcelesta's own deploy syncs its repo to the server (rsync). The Ondorio blocks were added on the server only, so they must also exist in the askcelesta **source repo's** `Caddyfile`, or the next sync removes them. Paste `docs/askcelesta-prompt.md` into that project.

## Admin view, variants and Search Console (added 2026-12-18)
- `ONDORIO_ADMIN_TOKEN` lives in `/home/ubuntu/ondorio/.env` (chmod 600); compose passes it through. Empty/unset makes `/admin` return 404. Read it on the server with `grep ADMIN /home/ubuntu/ondorio/.env`.
- Search Console: add `ONDORIO_GSC_TOKEN=<meta content>` (or `ONDORIO_GSC_FILE=<googleXXXX.html>`) to `.env`, then `docker compose -p ondorio up -d` to recreate. Then submit `/sitemap.xml`.
- Schema migrates in place on start (new receipt/outcome columns, traffic tables). Rollback to the old image keeps the volume; the added columns are ignored by old code.
- Ondorio-only updates never need an AskCelesta deploy.

- 2026-12-19: deployed code mode / normal mode rename, `/v1/classify`, context dimensions, mode marketing pages, `/prompts` -> `/normal` redirects. DB backup before restart: `/home/ubuntu/ondorio/pre-modes-backup.tgz`. Existing `general` rows migrate to `normal` on start. Sent ~210 read-only test requests (no receipts created) to populate the admin traffic view.

- 2026-12-19: Phase 2 trust (quarantine, reputation, signed responses; `signing.key` is created in the data volume on first start, keep it in backups), new pages (/docs /agents /trust /taxonomy), leaderboards/hubs removed (/code and /normal redirect to /taxonomy), llms-full.txt, /.well-known/mcp.json.

- 2026-12-21: UI/UX phases P0-P3 deployed with `scripts/ship.sh deploy` (version stays 0.5.6, server and static pages only, so no npm or registry publish). Includes the shared `/site.css`, `/tokens.css`, `/me`, results and State redesign, admin rework (shared tokens, `style-src 'self'` beside the nonce), Docs glossary and index, and separate caps for live (500/day) and imported (2000/day) receipts. Data backup taken by the script into `~/backups` on the host.
