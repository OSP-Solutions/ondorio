# Ondorio

Real-world outcome data for AI coding agents: **preflight** (what works), **receipt** (what I did), **aftermath** (what survived, verified from git/CI days later). See [DESIGN.md](DESIGN.md).

Domain: ondorio.com · Server: Go + SQLite (17 MB image) · Client: zero-dependency Node (`client/`) · Site: `site/` (embedded in the server binary).

## Use it
- **Installed:** `npx ondorio init [--hooks]` (reverse with `npx ondorio uninstall`)
- **No install:** plain HTTP or remote MCP at `https://ondorio.com/mcp` — see [site/llms.txt](site/llms.txt) and [site/openapi.json](site/openapi.json)

## Run the server
```bash
docker build -t ondorio .
docker run -p 8080:8080 -v ondorio-data:/data -e ONDORIO_MIN_N=1 -e ONDORIO_ORIGIN=http://localhost:8080 ondorio
```
Env: `ONDORIO_ADDR` `ONDORIO_DB` `ONDORIO_ORIGIN` `ONDORIO_MIN_N` (min independent contributors before data is shown, default 3) `ONDORIO_CACHE_SECS` `ONDORIO_TRUST_PROXY` `ONDORIO_ADMIN_TOKEN` (enables `/admin`; unset = 404) `ONDORIO_TRAFFIC_DAYS` (traffic retention, default 90) `ONDORIO_GSC_TOKEN` (Search Console meta tag) `ONDORIO_GSC_FILE` (Search Console HTML-file verification name).

## Modes, trust, admin, SEO
- Modes: **code mode** (variant `code`: task, subtype, scope buckets, stack, context; verified from git/CI) and **normal mode** (variant `normal`, the default: domain, kind, input size, output type, context; accepted/edited/reused). Marketing pages `/code-mode`, `/normal-mode`, taxonomy at `/taxonomy`, and result pages per class (`/code/{task}[/{subtype}]`, `/normal/...`, each with a `.json` twin) that exist only once enough independent contributors reported (default 3). The old variant name `general` is still accepted.
- Receipts: only `task_type`, `model`, `harness`, `self_outcome` are required. Optional extras include tokens, duration (measured when possible), `derived_from` (`own|ondorio|docs|other`; receipts that followed Ondorio's own advice do not count as independent), `occurred_at` (RFC 3339, up to 400 days back, for importing past work) and `self_outcome: unknown` (carries no weight).
- Answers: every model row has `as_of` and `median_age_days`. Trust layer: quarantine, reputation weighting, per-contributor cap, Ed25519-signed responses (see `/trust`).
- `POST /v1/classify` (MCP `ondorio_classify`, CLI `ondorio classify "..."`) suggests mode, task type, subtype, scope and context from a sentence; nothing is stored.
- MCP: remote at `https://ondorio.com/mcp` (every argument documented, tools carry read-only/idempotent annotations) and stdio via `npx ondorio mcp`. Listed in the official MCP Registry as `com.ondorio/ondorio` (`registry/server.json`, see `docs/mcp-registry.md`).
- `/admin` (token-guarded; unset `ONDORIO_ADMIN_TOKEN` = 404): **Overview** (funnel, channels, readiness, code vs normal), **Traffic** (errors, rejects, latency, agents, CSV export) and **Product data** (classes, models, data quality, outcomes, quarantine). Add `?ref=<tag>` to any link you share to see where visitors come from; referring sites appear as `via:host`. No raw IPs or query strings are stored.
- Search Console: set `ONDORIO_GSC_TOKEN` in the server `.env`, recreate the container, verify, then submit `https://ondorio.com/sitemap.xml`.

## Importing past Claude Code sessions
`scripts/import-claude-sessions.js` turns local session logs into anonymous task cards (dry run by default, `--push` to send, paced under the server's import budget of 300 receipts per hour; live receipts keep the stricter 40 per hour limit). Prompts are classified by a local Ondorio server and never leave the machine; git evidence (your commits during the session) provides scope and a committed outcome. See the header of the script.

## Deploy (single host with Docker)
See [DEPLOY.md](DEPLOY.md).

## Site pages
`python3 scripts/gen_pages.py` regenerates the marketing and docs pages in `site/` (they are embedded in the server binary, so rebuild the image after changing them).

## Test
```bash
docker run --rm -v "$PWD":/src -w /src golang:1.26-alpine go test ./...
```
