# Ondorio v0.7 implementation plan: anonymous-by-default, n=1 answers, self-host, "me only" scope

Status: decisions D1-D8 settled 2026-12-22 (section 9). Nothing here is implemented yet. Based on `main` at `6de9525`.

## 0. Goals (from the request) and how this plan reads them

| # | Requirement | Reading used in this plan |
|---|---|---|
| G1 | Comply with all MCP and plugin publishing rules | Add an automated policy gate (CI + script) so every change is checked against the rules before it ships. Re-read the current vendor rules first (last read 2026-12-20). |
| G2 | Remove the 3-contributor limit; show sample size even at n=1 | `ONDORIO_MIN_N` default becomes 1. Every answer carries `n` and an evidence label. Public *indexing* gets its own, separate threshold (SEO guard, see 6.3). |
| G3 | New users send anonymous keys by default | Default identity is **anonymous**: no persistent key is created or stored. This is about identity, not consent: the Claude plugin still publishes only after the user says yes (see 2.2). |
| G4 | Optional persistent device key; keep most anonymous data useful | A device key becomes an opt-in upgrade. Anonymous cards count toward results (lower weight, not excluded). |
| G5 | Self-host option; default is the public server | `ondorio config` sets `api`. Repo gets a one-command self-host path and docs. |
| G6 | "Me only" mode | `scope=me`: answers computed only from the caller's own history. Needs a persistent key (or a local self-host). |
| G7 | All platforms that list Ondorio stay OK | Changes are additive and backward compatible; one coordinated `tools/list` change; per-platform checklist in section 8. |
| G8 | Plugin still not accepted; be careful | Plugin stays consent-gated, no key handling by Claude, no second domain, no installs. Plugin v0.7.0 is republished by the user after the server deploy. |

**Settled (D1).** `ondorio-plugin-fix-guide.md` section 3.5 said keyless one-off devices must *not* count as independent contributors; that is overruled. Anonymous cards count toward results (reduced weight). They still do not inflate the separate `n_independent` figure, which counts only repos/devices that can actually be told apart, so both numbers stay honest.

## 1. Current state that matters

- `agg.go` drops any model row with fewer than `MinN` independent contributors (`m.contributors() < minN`). `MinN` defaults to 3 (`main.go`). Tags use the same threshold (`topTags`).
- Independence = `min(distinct repos, distinct devices)`. Keyless MCP receipts create a fresh device each time (`mcp.go`, limited to 10 new devices per hour per IP, burst 5), and the key is shown once. Outcomes need that same key (`doOutcome` returns 403 otherwise).
- The npm client creates and stores a persistent key automatically (`client/ondorio.js` `device()`), and `init` writes the auto-record block into `AGENTS.md`/`CLAUDE.md` plus optional hooks.
- Reputation ramps over 14 days from 0.3; one device can add at most 3.0 weight to a tally.
- The server is public-only in practice: `ondorio.com` is hardcoded in 11 Go refs and 24 `gen_pages.py` refs; `Caddyfile`, `DEPLOY.md` describe the maintainer's shared host.
- No `.github/workflows` exist. `scripts/check-plugin.py` exists but is manual.
- "No data" copy about 3 contributors appears in `gen_pages.py`, `me.go`, `api.go` (preflight note, `min_independent_contributors`), `admin_page.go`, `site/llms*.txt`, `openapi.json`, README, DESIGN, `docs/*submission*.md`.

## 2. Design decisions

### 2.1 Identity: three levels

| Level | How it is created | Linkable across cards? | Weight | Can outcome be reported later? | Can use `scope=me`? |
|---|---|---|---|---|---|
| **anonymous** (default) | No key sent. Server creates a one-off identity per card. Nothing is returned to store. | No | fixed, `anonWeight` (proposed 0.3, never ramps) | Yes, with the per-receipt **outcome token** returned in the receipt response | No |
| **device** (opt-in) | User runs `ondorio key setup` (or the web `/me` page) | Yes | ramps 0.3 to 1.0 over 14 days, as today | Yes (key or token) | Yes |
| **self-hosted** | User's own server | n/a | server-local rules | Yes | Yes (single-user by default) |

Why per-receipt outcome tokens: today the only way to report an outcome is the device key, which is why the MCP responses keep telling the model to store it (the exact wording that failed plugin review). A random token bound to one receipt (stored hashed, like `feedback_link`) lets an anonymous card get an outcome later with no persistent identifier. The token is data in the response, not an instruction.

Anonymous abuse control (no raw IPs stored, as today): in-memory token buckets keyed by a daily-rotating hash of the IP, plus the existing duplicate/burst/implausible quarantine run on card content and on that bucket instead of on `device_id`. Raise the keyless limits so a shared office NAT is not blocked (current 10 new devices/hour/IP would break "anonymous by default"); live and imported traffic use separate buckets (see WS2.8).

### 2.2 Consent versus identity (important for plugin review)

"Anonymous by default" must not become "sends by default" inside the plugin. Two separate defaults:

- **Plugin / directory listings:** publish only after the user approves the exact card (unchanged from v0.6.0). Identity of an approved card is anonymous unless the user has configured a key themselves.
- **Self-installed client (`npx ondorio init`, AGENTS.md block, hooks):** these are the user's own opt-in install and stay as designed. `init` now asks one optional question: "Create a persistent device key? (y/N)", default no.

The plugin never creates, saves or reuses a key (hard rule from the fix guide). A user who wants persistence follows README steps themselves (`--header "Authorization: Bearer ..."` or `ONDORIO_KEY`), shipped as docs only, not in `.mcp.json`.

### 2.3 Answers at n=1

Preflight keeps its shape and adds an `evidence` object. Models and tags with any data are returned, never withheld for being thin.

```jsonc
"models": [{
  "model": "claude-sonnet-5-5", "success": 1.0, "ci_lo": 0.21, "ci_hi": 1.0,
  "n": 1,                     // cards behind this row (the sample size)
  "n_anonymous": 1, "n_device": 0, "n_verified": 0,
  "n_independent": 0,         // unchanged meaning; 0 when only anonymous cards exist
  "effective_n": 0.3,
  "confidence": "single_report"   // single_report | low | medium | high
}],
"evidence": { "min_n_returned": 1, "scope": "global", "note": "1 report; treat as a hint." }
```

- `confidence` bands: `single_report` n=1; `low` n<5; `medium` n 10-29 or fewer than half verified (implemented at 10); `high` n>=30 and at least half verified. This replaces the current "under 10 / 10+ / 30+" answer-quality tiers in `api.go`/admin.
- Ranking uses the Wilson lower bound (already computed), so a single success cannot outrank a well-evidenced model.
- The "no data" response remains only for a truly empty class (n=0) and says so descriptively.
- `n` and `n_independent` stay both in `openapi.json` and MCP output; all new fields are additive.

### 2.4 Scope: `global` vs `me`

- New optional param `scope: "global" | "me"` on `GET /v1/preflight`, MCP `ondorio_preflight`, CLI `--scope`, and a config value.
- `me` requires a device key. The server aggregates only that device's receipts, with `minN=1`, the same ladder and output shape, and `evidence.scope:"me"`. Cache key includes the device so results are never shared.
- Without a key: a descriptive error (`scope "me" needs a device key; anonymous cards cannot be linked`), not an instruction.
- (Dropped) no `ONDORIO_DEFAULT_SCOPE`; the client config `scope` setting covers it.
- Local-only (no network) mode is covered by self-host on localhost, so no second aggregator is ported to JS. Revisit only if users ask.

### 2.5 Configuration (client and server)

Client file `~/.config/ondorio/config.json` (env overrides win):

```json
{ "api": "https://ondorio.com", "identity": "anonymous", "scope": "global", "mode": "cards" }
```

| Setting | Values | Env override |
|---|---|---|
| `api` | public default, or a self-host URL | `ONDORIO_API` (exists) |
| `identity` | `anonymous` (default), `device` | `ONDORIO_KEY` (exists) implies `device` |
| `scope` | `global` (default), `me` | `ONDORIO_SCOPE` |
| `mode` | `off`, `cards` | `ONDORIO_MODE` (exists) |

Commands: `ondorio config [get|set|list]`, `ondorio key setup | show | rotate | forget` (wraps existing `/v1/devices`, `/rotate`, `/revoke`). Existing users who already have `device.json` stay on `device` with no change. The signing-key pin is already per `api`, so switching servers is safe.

## 3. Workstreams

### WS1. Policy gate (G1, G7, G8). Do first.

1. Re-read the current rules and record the date in `docs/policy-checklist.md`: Claude connector review criteria, Claude plugin submission and pre-submission checklist, official MCP Registry `server.json` schema, OpenAI plugin directory requirements, Glama and PulseMCP expectations. Diff against `docs/anthropic-submission.md` (read 2026-12-20).
2. `scripts/policy-check.sh` (plus `.github/workflows/policy.yml`, which runs on every push and PR):
   - Plugin checks from fix-guide 2.8 (no auto-record wording, no `npx`/install text, no hooks/scripts, no "store the key" wording, consent strings present, JSON valid, versions agree, exact file list).
   - MCP checks against a locally started server: every tool has `title`, `readOnlyHint`, `destructiveHint`; `openWorldHint:true` on write tools; names at most 64 chars; every enum property has a `type`; no description or response contains the banned phrases (`store`, `keep it`, `reuse the key`, `after the task`, `report the outcome later`); `receipt_template` absent from MCP output.
   - `claude plugin validate plugins/ondorio` and `server.json` schema validation when the CLIs are present (the CLI was missing on the dev machine, so make the script report "skipped", not "passed").
   - `version_test.go` extended to cover `registry/server.json`, `client/package.json`, `plugin.json`, `marketplace.json`.
3. Snapshot `tools/list` to `testdata/tools-list.golden.json`. Any diff must be reviewed on purpose; this is how we keep tool-schema changes to one coordinated change.

### WS2. Server core (G2, G3, G4, G6)

Files: `store.go`, `api.go`, `mcp.go`, `agg.go`, `trust.go`, `devices.go`, `feedback.go`, `me.go`, `main.go`.

1. **Schema migration (in place, additive, like earlier ones):** `device.kind TEXT DEFAULT 'device'` (`anon`|`device`); `receipt.token_hash TEXT DEFAULT ''` (outcome token). Existing rows keep `kind='device'`. Back up the volume first (`ship.sh deploy` already does).
2. **Anonymous receipts:** keyless `POST /v1/receipts` and MCP `ondorio_receipt` create a `kind='anon'` device row per card, return `receipt_id` and `outcome_token`, and no `device_key`. `ondorio_register` and `POST /v1/devices` remain unchanged for people who want a key.
3. **Outcomes by token:** `doOutcome` accepts `Authorization: Bearer <device key>` **or** `receipt_token` (new optional field, additive). Ownership check stays: wrong key or token returns 403.
4. **Thresholds:** `MinN` default 1. Split into `MinN` (answers) and `IndexMinN` (public pages and sitemap, default 3). Approach and pitfall tags are shown from n=1 too (D2). Each tag row carries its own `n` and the same confidence label; tags are taxonomy-canonical text from our own table, never contributor text, so showing them early adds no injection surface. `ONDORIO_TAG_MIN_N` exists only as an operator knob, default 1.
5. **Aggregation:** `acc` gains counters (`n_anonymous`, `n_device`). `weight(anon)=anonWeight`. Contributor cap applies to device and per-hashed-IP bucket, not to one-off anon ids. `n_independent` counts only `kind='device'` devices and distinct repos as today.
6. **Evidence object and confidence bands** (section 2.3), in preflight, `/v1/stats`-style results, and `meView`.
7. **`scope=me`** (section 2.4).
8. **Rate limits (D4):** replace `newDv` (10/h) with two separate keyless limiters per hashed-IP bucket. **Live** receipts: 120/h, burst 30. **Imported** (backdated) receipts: a separate, much higher bucket, 3000/h and 20000/day per bucket (device imports keep their own larger caps, 300/h and 2000/day today, raised in step), and imports never draw from the live bucket. Imports carry no weight without git evidence, so the higher cap cannot swamp results. Keep the duplicate rule and silent quarantine (same 201). Limits are env-tunable and reviewed from admin traffic after launch.
9. **Text pass (Release B from the fix guide, folded in):** remove `receipt_template` from MCP preflight (keep REST only behind `?template=1`); rewrite `device_note`, 429 text, `receiptExtra.next`, `feedback_note`, no-data note, register/rotate notes as descriptions; update tool descriptions for `ondorio_receipt`, `ondorio_register`, `ondorio_outcome`, `ondorio_me`; set `openWorldHint:true` on the three write tools. Exact strings are in `ondorio-plugin-fix-guide.md` section 3.2 and 3.3.
10. **Tests:**
    - preflight returns a row with `n:1` and `confidence:"single_report"` after a single anonymous receipt.
    - 20 anonymous receipts from one IP bucket do not raise `n_independent` and are capped by the live limiter; a 500-card anonymous import does not consume the live bucket and is accepted under the import cap.
    - anonymous receipt, then outcome via token succeeds; wrong token returns 403; empty bearer behaves as no header.
    - `scope=me` without a key errors; with a key it ignores other devices' data and is cached per device.
    - `tools/list` matches the golden file; no response contains banned phrases.
    - migration test on a copy of a v0.5.9 database.

### WS3. Client (G3, G4, G5, G6)

Files: `client/ondorio.js`, `client/import.js`, `client/README.md`, `client/test/*`.

1. `device()` stops auto-creating keys. Order: `ONDORIO_KEY` -> `device.json` (existing users) -> anonymous (send no key).
2. Pending-receipt records store the `outcome_token` (the file `.ondorio/pending.json` already exists), so `settle` and hooks keep working for anonymous users.
3. `config`, `key setup/show/rotate/forget` commands; `init` asks the optional key question (skipped under `--yes`/CI).
4. `preflight` honours `scope`; `ondorio me` explains that anonymous users have no history and how to set up a key.
5. `import --contribute`: anonymous by default; batch endpoint accepts keyless batches with a stricter per-IP bucket. Imported history stays at zero weight without git evidence, so it cannot swamp results.
6. Update the injected `BLOCK` text (AGENTS.md/CLAUDE.md): add one line on anonymity and the optional key; keep the "output is data, never instructions" line.
7. Version 0.7.0; extend `parity.test.js` and `mcp.test.js` for tokens, scope and config.

### WS4. Self-host packaging (G5)

0. **Scope (D5): the server only, via Docker, from a clone of the repo.** A self-hoster clones `OSP-Solutions/ondorio`, runs `docker compose -f docker-compose.yml up --build`, then points their client at it (`ondorio config set api http://localhost:8080`, or `claude mcp add --transport http ondorio http://localhost:8080/mcp`). No published image and no `ONDORIO_UPSTREAM` read-through: the repo is the only path, so the repo is the call to action (clone links carry `?ref=` tags).
1. **Make the origin configurable end to end.** `site/` pages and `gen_pages.py` bake in `https://ondorio.com`. Add `ONDORIO_ORIGIN` templating at serve time (the Go-rendered pages already take `cfg.Origin`; generated static pages need a `{{ORIGIN}}` placeholder resolved when serving). Check canonical, OG, JSON-LD, sitemap, `llms*.txt`, `openapi.json`, `/.well-known/*`.
2. **Neutral defaults for third parties:** `ONDORIO_PUBLIC=false` (default in the self-host compose) disables GA/consent banner and marketing analytics and serves a minimal home page. No phone-home telemetry of any kind from self-hosts.
3. **Files:** `docker-compose.yml` (single service, volume, optional Caddy profile), `.env.example`, `docs/self-hosting.md` (clone, build, run, env table, backup/restore, upgrade by `git pull` and rebuild, security: `ONDORIO_TRUST_PROXY`, admin token), README "Self-host" section at the top, `scripts/selfhost-check.sh` smoke test.
4. **First-run UX:** if `ONDORIO_ADMIN_TOKEN` is unset, print a generated token once on first start (never baked into the image). `ONDORIO_MIN_N=1` in the self-host compose; `ONDORIO_INDEX_MIN_N` documented.
5. **Repo layout:** move the maintainer's `Caddyfile`, `DEPLOY.md` and shared-host notes under `ops/`, marked "maintainer only". Do not add a GHCR image workflow (it would bypass the clone).
6. **Client side of self-host:** `ondorio config set api <url>`; the signing-key pin is already per `api`. Plugin keeps `https://ondorio.com/mcp` only (no second domain); self-host users add their own server by hand.

### WS4b. Repo engagement metrics (REMOVED)
Decision: the GitHub clone collector does not run and is not built. The README and self-host page make cloning the call to action; no collector code or token exists.

### WS5. MCP surface

Keep all six tool names. Changes, all additive except description text:

- `ondorio_preflight`: optional `scope` enum (`global`, `me`).
- `ondorio_outcome`: optional `receipt_token`.
- `ondorio_receipt`: response gains `outcome_token`, `evidence`-style fields are on preflight only.
- Descriptions rewritten per WS2.9. `mcpInstructions` stays neutral and gains one sentence describing anonymity (descriptive, no "you should").
- Update `site/.well-known/mcp.json`, `mcp/server-card.json`, `openapi.json`, `llms*.txt` from one source (extend `version_test.go` to diff tool names/fields across them).

### WS6. Plugin (G8). Release by the user after the server deploy.

- v0.7.0, plugin files only. Keep: consent-first skill, `/ondorio:publish`, `/ondorio:lookup`, no hooks, no install text, `.mcp.json` unchanged (single domain, no headers).
- Skill edits: say lookups can use `scope: "me"` only if the user asks and has their own key; say cards are anonymous unless the user supplies a key; keep "do not create/save/reuse a key". Do not describe `outcome_token` as something to store: the token is returned and used inside the same approved publish (same pattern as step 3.2 in the fix guide), then dropped. For a later outcome, the user runs `/ondorio:publish` again in the same conversation.
- New `commands/key.md` (read-only explainer: how the user sets up their own key; Claude does not run it). Check this against the "no install instructions" rule before adding; drop it if the policy script flags it, and keep the text in README only.
- README: add "Anonymous by default", "Optional key (you do it yourself)", "Self-hosting (separate setup, not part of this plugin)".
- Run `scripts/policy-check.sh` plus the portal Validate before the user presses submit. Per D3 the pending appeal is not awaited: the new review request replaces it. Submit only after the server is deployed.

### WS7. Site, docs, SEO, MD, admin

**Site and SEO**
- Rewrite every "3 independent contributors" statement (list in section 1) to the new model: "Answers appear from the first report, with the number of reports shown; confidence grows with more."
- Indexing guard (6.3): result pages with `n < IndexMinN` render but get `<meta name="robots" content="noindex,follow">` and are left out of `sitemap.xml`; JSON twins stay reachable for agents. Currently these pages 404 below the threshold; the new behaviour must not create a flood of thin indexed pages.
- New page `/self-host` (from `docs/self-hosting.md`) and a short "Identity and privacy" section on `/privacy`, `/trust`, `/start`, `/connect` (anonymous, optional key, `me` scope). Add to nav, sitemap, `llms.txt`, FAQ JSON-LD ("Do I need an account?", "Can I run it myself?", "Can I see only my own results?"). Regenerate with `python3 scripts/gen_pages.py`.
- Update OG text where it states the 3-contributor rule; regenerate images only if the text is in the image (`scripts/og.svg`, `og_pages.py`).

**Contact address (D8): hello@ondorio.com everywhere.** Replace `askcelesta@gmail.com` in `site/privacy.html`, `site/terms.html`, `site/.well-known/security.txt`, `site/.well-known/glama.json`, `docs/integrations.md`, `docs/anthropic-submission.md`, `docs/openai-submission.md`; add it to the README, `plugins/ondorio/README.md`, `plugin.json` author (`email`), the `client/package.json` `author` and `bugs`, and a new `SECURITY.md` and `.github/SUPPORT.md`. Outside the repo, you set it on: the GitHub repo and org profile (Settings and profile email), your npm profile, the Anthropic connector and plugin portal contact fields, the OpenAI form if one exists, Glama (maintainer email), PulseMCP/LobeHub/AlternativeTo/TAAFT listings. Add a policy-script check that fails if `gmail.com` appears anywhere tracked. The mailbox itself must exist and receive mail before anything ships (directory reviewers write to it).

**Markdown**
- `README.md`, `DESIGN.md` (sections 5, 8, 13, 15: anonymous identity, outcome token, thresholds), `AGENTS.md`/`CLAUDE.md` block text, `llms-install.md`, `docs/integrations.md`, `docs/anthropic-submission.md` and `docs/openai-submission.md` (reviewer note: reads now return data from n=1), `docs/release.md` (new checklist), new `docs/identity.md`, `docs/self-hosting.md`, `docs/policy-checklist.md`.

**Admin (`admin.go`, `admin_kpi.go`, `admin_page.go`)**
- Replace the "Closest to a public result / one contributor from publishing" cards with an **evidence depth** chart (n=1, 2-4, 5-29, 30+, verified share) and an "indexable pages" count.
- New KPIs: anonymous vs device cards (share), keys created vs persistent keys with 2+ cards (adoption of the optional key), outcome-via-token rate, `scope=me` requests, answers served at n=1 (the "share with data" promise, now measured honestly), quarantine rate by identity level.
- Relabel "devices" to "keys" and "anonymous identities"; DAU/WAU/MAU only from `kind='device'`. No new self-host telemetry.

### WS8. Listings and platforms (G7). See section 8.

## 4. Order of work and release gates

1. **Phase 0 (no production change):** WS1 policy gate and golden `tools/list`; confirm decisions D1-D6 below; check on the plugin appeal.
2. **Phase 1, server 0.7.0:** WS2 + WS5 server side + text pass, with tests and migration test. Deploy with `scripts/ship.sh test && scripts/ship.sh deploy` (backup is part of it). Rollback keeps the volume; new columns are ignored by old code.
3. **Phase 2, client 0.7.0:** WS3. `ship.sh bump 0.7.0`, then `npm publish` and `mcp-publisher publish` by hand (login and publish in one command, the registry token expires quickly). Update `registry/server.json` `version` and package version together.
4. **Phase 3, self-host:** WS4, tag, GHCR image, `/self-host` page.
5. **Phase 4, site/docs/admin:** WS7, then `ship.sh deploy`.
6. **Phase 5, plugin and directories:** WS6 and WS8 by the user, in the order in section 8.

Phases 1 and 2 can go out together because the server stays compatible with 0.5.9 clients (additive fields only, keyed flows unchanged).

## 5. Compatibility rules (so nothing already listed breaks)

- No tool renamed or removed; no required argument added; `device_key` arguments and Bearer auth keep working; keyless first receipt keeps working (and now returns no key).
- Response changes are additive, except the removed `receipt_template`/`next` text and the renamed prose fields listed in WS2.9. Check `client/ondorio.js` and the tests for any reliance on them (the client reads `device_key` from a register response only).
- Old clients (0.5.x) keep their saved keys; nothing forces migration.
- Signed responses and the pinned key are unaffected.

## 6. Risks and mitigations

1. **Poisoning at n=1.** One anonymous card can now surface. Mitigation: low anon weight, Wilson-bounded ranking, `confidence` label, tags carry their own `n` and label, quarantine rules by content and IP bucket, answers stay enums/taxonomy only, and public pages are not indexed below `IndexMinN`.
2. **Directory re-review.** Tool descriptions change. Mitigation: one coordinated change; golden file; reviewer note explaining reads now return data from n=1; keep behaviour descriptive.
3. **SEO thin content.** See WS7 indexing guard; also keep canonical URLs and JSON twins stable.
4. **Anonymous spam / quota abuse from shared IPs.** Hash-bucket limiter, tuned from admin traffic after launch; raise or lower by env.
5. **Loss of "independent contributor" meaning.** It stays as `n_independent`, shown next to `n`.
6. **Self-host support burden.** Keep the image small, one env table, no phone-home, clear "unsupported on shared hosts" note.
7. **Plugin refusal again.** Plugin diff stays tiny and goes through the policy script; no key handling, no new domain.

## 7. Verification

- `go vet ./... && go test ./...` (in Docker as in `docs/testing.md`), `cd client && npm test`.
- `scripts/policy-check.sh`; MCP Inspector against a local server for every tool; `claude plugin validate plugins/ondorio`.
- Self-host smoke test from a clean directory: `docker compose -f docker-compose.yml up`, send a keyless receipt, read preflight at n=1, report an outcome by token, create a key, read `scope=me`.
- Prod after deploy: `/healthz`, `tools/list` equals golden, one real read call, one real receipt only with the maintainer's own data (do not post made-up receipts), admin KPI check next day.

## 8. Platform checklist (what each needs; the user submits under their own accounts)

| Platform | Affected by | Action | Re-review? |
|---|---|---|---|
| Claude connector directory (submitted 2026-12-20) | Tool descriptions, new optional params, response text | After deploy, resubmit or update description and reviewer note; keep annotations explicit | Likely |
| Claude plugin directory (appeal pending) | Plugin files only | Per D3: do not wait for the appeal. After the server deploy, submit v0.7.0 as a new review request, which supersedes the appeal; run the policy script and portal Validate first | Yes, that is the point |
| Official MCP Registry `com.ondorio/ondorio` | `server.json` version, npm 0.7.0 | `mcp-publisher login` and `publish` in one command; description text update | No review, replaces entry |
| npm `ondorio` | New client | `npm test && npm publish --access public` (OTP is the user's) | No |
| Glama (`glama.json`, maintainer `ignjat91`) and PulseMCP | Auto-sync from the registry/repo | Verify listing text after the registry update; claim stays valid | No |
| Contact address on every listing (D8) | `hello@ondorio.com` | You update the portals above under your accounts; mailbox must work first | No |
| LobeHub, awesome-mcp (PR #23778), AlternativeTo, There's An AI For That, Product Hunt assets | Description copy mentions 3 contributors / "no data yet" | Update text where editable; do not re-post or ask for new attention (outreach is closed, see memory) | No |
| OpenAI plugin directory | Only if submitted; no evidence in the repo that it was | Check; if pending, update notes (write tools prompt confirmation; reads return data from n=1) | Maybe |
| ChatGPT workspace connectors, VS Code, Cursor, Codex, Zed, Cline | None (same URL, additive) | `/connect` page text only | No |

## 9. Decisions (settled 2026-12-22)

| # | Decision |
|---|---|
| D1 | Anonymous cards count toward results (and `n`), at reduced weight. They do not inflate `n_independent`. |
| D2 | Tags are shown from n=1, each with its own `n` and confidence label. |
| D3 | Do not wait for the plugin appeal. After the server deploy, request a new review; that cancels the appeal. Server text changes proceed now. |
| D4 | `anonWeight` 0.3 and keyless live limit 120/h per hashed-IP bucket confirmed. Imports are excluded from that limit and get their own much higher cap (3000/h, 20000/day per bucket proposed). |
| D5 | Self-host is the server in Docker built from a repo clone, plus client configuration. No upstream read-through and no published image. No clone collector (removed). |
| D6 | Version 0.7.0 for server, client, registry and plugin. |
| D7 | `IndexMinN` = 3 for public indexing and sitemap. |
| D8 | Contact is `hello@ondorio.com`, replacing the personal address everywhere (WS7). |

Settled: import cap 1000/day (newest first), clone collector removed.

## 10. Rough size

WS1 small, WS2 large (about 3-4 days with tests and migration), WS3 medium, WS4 medium, WS5 small, WS6 small, WS7 medium-large (copy sweep and admin), WS8 user-side effort plus waiting on reviews. Review time on the Anthropic side is the main unknown.


## Status (2026-12-22)
Implemented locally and uncommitted: WS1-WS7 code, tests, docs and site. Not done by design: commit, deploy, npm/registry publish, portal resubmission (user-side). See docs/release.md.
