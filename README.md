# Ondorio

Real-world outcome data for AI agents, for coding and everyday work: **preflight** (what works), **receipt** (what I did), **aftermath** (what happened afterwards: checked from git/CI days later by the installed client, otherwise reported by the agent or the person). See [DESIGN.md](DESIGN.md).

Ondorio is early. Many kinds of work have few reports or none. Every figure shows how many reports and senders it rests on; until there are enough to compare, treat community figures as hints. [What happens to your data](https://ondorio.com/privacy#data).

Domain: ondorio.com · Server: Go + SQLite (17 MB image) · Client: zero-dependency Node (`client/`) · Site: `site/` (embedded in the server binary).

## Identity, scope and your own server
- **Anonymous by default.** A card sent without a key gets a one-off identity and a `receipt_token` for reporting its outcome later. Nothing links it to you or to your other cards. Anonymous cards count toward every sample size at a fixed low weight, never as independent contributors.
- **Optional device key.** `npx ondorio key setup` creates one so your cards are grouped and you can see your own history (`npx ondorio me`). Never created for you.
- **Only my data.** `npx ondorio config set scope me` (needs a key) answers from your own receipts only.
- **Your own server.** The public server is the default. To run your own: `git clone`, `docker compose up --build -d`, then `npx ondorio config set api http://localhost:8080`. Guide: [docs/self-hosting.md](docs/self-hosting.md). Details of the identity model: [docs/identity.md](docs/identity.md).
- Questions, privacy and removal requests: hello@ondorio.com

## Use it
- **Installed:** `npx ondorio init --hooks` (recommended for Claude Code; plain `init` for other agents; reverse with `npx ondorio uninstall`). `npx ondorio me` shows what happened to your own receipts.
- **Connect an assistant:** one URL, no sign-in, `https://ondorio.com/mcp`; per-client steps at https://ondorio.com/connect (Claude, ChatGPT workspaces, Claude Code plugin, VS Code, Cursor, Codex, Zed, Cline)
- **Your past sessions:** `npx ondorio import` (local report on Claude Code and Codex logs; `--contribute` previews anonymous cards and asks first)
- **No install:** plain HTTP or remote MCP at `https://ondorio.com/mcp` — see [site/llms.txt](site/llms.txt) and [site/openapi.json](site/openapi.json)

## Run the server
```bash
docker build -t ondorio .
docker run -p 8080:8080 -v ondorio-data:/data -e ONDORIO_ORIGIN=http://localhost:8080 ondorio
```
Env: `ONDORIO_ADDR` `ONDORIO_DB` `ONDORIO_ORIGIN` `ONDORIO_MIN_N` (reports an answer needs, default 1: answers show from the first report with the sample size) `ONDORIO_INDEX_MIN_N` (reports before a result page is indexed and listed in the sitemap, default 3) `ONDORIO_ANON_LIVE_PER_HOUR` (120) `ONDORIO_ANON_IMPORT_PER_DAY` (1000) `ONDORIO_ANON_DUP_PER_DAY` (50) `ONDORIO_PUBLIC=false` (self-host: no analytics, admin token generated on first start) `ONDORIO_CACHE_SECS` `ONDORIO_TRUST_PROXY` `ONDORIO_ADMIN_TOKEN` (enables `/admin`; unset = 404) `ONDORIO_TRAFFIC_DAYS` (traffic retention, default 90) `ONDORIO_GSC_TOKEN` (Search Console meta tag) `ONDORIO_GSC_FILE` (Search Console HTML-file verification name).

## Modes, trust, admin, SEO
- Modes: **code mode** (variant `code`: task, subtype, scope buckets, stack, context; verified from git/CI) and **normal mode** (variant `normal`, the default: domain, kind, input size, output type, context; accepted/edited/reused). Marketing pages `/code-mode`, `/normal-mode`, taxonomy at `/taxonomy`, and result pages per class (`/code/{task}[/{subtype}]`, `/normal/...`, each with a `.json` twin) that exist only once enough independent contributors reported (default 3). The old variant name `general` is still accepted.
- Receipts: only `task_type`, `model`, `harness`, `self_outcome` are required. Optional extras include tokens, duration (measured when possible), `derived_from` (`own|ondorio|docs|other`; receipts that followed Ondorio's own advice do not count as independent), `occurred_at` (RFC 3339, up to 400 days back, for importing past work) and `self_outcome: unknown` (carries no weight).
- Answers: every model row has `as_of` and `median_age_days`. Trust layer: quarantine, reputation weighting, per-contributor cap, Ed25519-signed responses (see `/trust`).
- `POST /v1/classify` (MCP `ondorio_classify`, CLI `ondorio classify "..."`) suggests mode, task type, subtype, scope and context from a sentence; nothing is stored.
- MCP: remote at `https://ondorio.com/mcp` (every argument documented, tools carry read-only/idempotent annotations) and stdio via `npx ondorio mcp`. Listed in the official MCP Registry as `com.ondorio/ondorio` (`registry/server.json`, see `docs/release.md`).
- `/admin` (token-guarded; unset `ONDORIO_ADMIN_TOKEN` = 404): **Overview** (funnel, channels, readiness, code vs normal), **Traffic** (errors, rejects, latency, agents, CSV export) and **Product data** (classes, models, data quality, outcomes, quarantine). Add `?ref=<tag>` to any link you share to see where visitors come from; referring sites appear as `via:host`. No raw IPs or query strings are stored.
- Search Console: set `ONDORIO_GSC_TOKEN` in the server `.env`, recreate the container, verify, then submit `https://ondorio.com/sitemap.xml`.

## Importing past sessions
`npx ondorio import` reads Claude Code (`~/.claude/projects`) and Codex (`~/.codex/sessions`) logs (or a ChatGPT data export: `--chatgpt=export.zip`) on your machine and prints a report by model and task type; nothing is sent. `--contribute` previews the exact anonymous cards and asks first; `--all` sends them in batches of 25 to `POST /v1/receipts/batch` (resumable). Everyday (non-git) sessions are sent as a task domain only. Cards also carry `scope.autonomy` (one-shot, guided or interactive, from the number of user turns) and, for coding sessions, approach tags only where tool use clearly shows them (plan mode, sub-agents, tests run before the first edit, reads before the first edit). Sessions whose task type cannot be told are held back unless `--include-other`. Coding sessions also get git-checked survival and rewrite signals when old enough; a later `import --contribute` sends updates for sessions already sent. Every import saves a local-only summary (`~/.config/ondorio/history.json`, skip with `--no-history`) that `ondorio preflight` shows as `your_history`. Imported cards have their own budget (300 per device per hour, 2000 per day) that never counts against live receipts, which keep their own limits (40 per hour, 500 per day). Sessions with no checkable result carry no weight; a commit found in git counts as a self-report. Maintainers' bulk tool: `scripts/import-claude-sessions.js` (see its header).

## Public pages
`/connect` (setup per client with a tool picker), `/me` (your own receipts, read with your device key in the browser), `/state` (live counts and which task types have results; never per-model figures below the minimum), `/start`, `/try`, `/code-mode`, `/normal-mode`, `/docs`, `/agents`, `/trust`, `/taxonomy`.

## Release and deploy
One script: `scripts/ship.sh test | bump X.Y.Z | deploy | publish | check` (needs `.deploy.env`, gitignored: `HOST=` and `KEY=`). Server-only changes need just `deploy`; client changes also need `bump`, then `publish` (npm and registry, by hand). Details: [docs/release.md](docs/release.md), host layout: [ops/DEPLOY.md](ops/DEPLOY.md) (maintainer only).

## Site pages
`python3 scripts/gen_pages.py` regenerates the marketing and docs pages in `site/`, plus the shared `site.css` (design tokens, light and dark), `tokens.css` (tokens only, also used by the admin), `glossary.js` (from `GLOSSARY` in the script, used for Docs and first-use tooltips), `_header.html` and `_footer.html` (spliced into the Go-rendered pages, never served) (they are embedded in the server binary, so rebuild the image after changing them).

## Test
```bash
docker run --rm -v "$PWD":/src -w /src golang:1.26-alpine go test ./...
```

## Docs
`docs/release.md` (shipping), `docs/integrations.md` (client matrix and directory copy), `docs/launch.md` (one-off launch posts), `docs/testing.md` (try it against a sandbox).

## UI notes
- One stylesheet (`/site.css`) styles every public page, including the Go-rendered results, `/state` and `/taxonomy`; pages work without JavaScript. The admin keeps its nonce-only script policy and shares only the tokens (`/tokens.css`).
- Admin: URL-state tabs and filters, needs-attention strip, period-over-period deltas and sparklines, sortable tables, crosshair charts with a colour-blind-safe palette. All text is set with `textContent`.
- Vocabulary: public copy says "set aside" for what the code calls quarantine; terms are defined in the Docs glossary.

## Known gaps
No Claude.ai export importer (needs a sample file); the ChatGPT export importer (`--chatgpt=`) only keeps the last 400 days. Imported coding sessions carry a commit signal (a self-report) and, when old enough and checkable from git, survival (7 days) and rewrite (14 days) signals; squash-merged and unmerged work is left unknown. The `rewritten` share comes from `git blame`; it is left out when more than 60 files changed, when files were renamed, or when blame fails. Independence counts repos as well as devices. Classifier is keyword-based and English-first. Details of past decisions are in git history.

<!-- clauderules-verify:zVzwugDQGwvgKVsJDI9CVKjG -->
