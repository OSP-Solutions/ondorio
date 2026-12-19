# Consistency audit: marketing pages, SEO, docs, code (2026-12-19)

Status: all items resolved in 0.5.1 except G1 (imported-session weight: left as is, wording corrected), G5 (no client scrubber: wording corrected) and G6 (export importers: need sample files). A10 and A11 are now enforced by tests (`version_test.go`); A12/G2 by `client/test/init.test.js`; G3 by device adoption in `device()`; G4: leaderboard API kept and documented in llms.txt, the HTML routes stay as redirects.

Checked: every page in `site/`, `llms.txt`, `llms-full.txt`, `openapi.json`, `.well-known/*`, READMEs, client help, registry/package metadata, against the Go server and Node client. Nothing in this file has been changed yet; each item has a proposal. "Decision" items need you.

## A. Disagreements (docs or pages say one thing, code does another)

| # | Where | Says | Code does | Proposed change |
|---|---|---|---|---|
| A1 | docs, agents, start (3 places in `gen_pages.py`: lines ~282, 291-293, 382) | ChatGPT users "create a custom GPT Action and import openapi.json" | OpenAI is retiring Custom GPT Actions; `/connect` already says so | Replace with the `/connect` instructions (custom MCP server, Business/Enterprise/Edu) plus the `/try` fallback. Keep the OpenAPI link only under "plain HTTP". |
| A2 | trust page: "Secrets in free text are scrubbed client-side" | scrubbing exists | The client has no scrubber (it never sends free text); server only validates `approach_note` (280 chars, control characters) and quarantines flagged notes (`note-flagged`) | Reword: "Free text is limited to 280 characters, checked for control characters and injection-like text, and never returned." Or build a client scrubber (see G5). |
| A3 | start page + data story: "Imported history carries no weight until git evidence confirms it" | confirmed imports count | Import sends only `committed:true`. `evaluate()` gives that the lowest weight (`wSelf` 0.2, not verified); only `ci_passed` / `pr_merged` / `survived_7d` reach 0.5-1.0. Unknown-outcome imports have weight 0 (correct) | Reword: "Imported sessions with no checkable result carry no weight; a commit found in git counts like a self-report (lowest weight)." Or make a decision on G1. |
| A4 | `/state`, admin: "outcome checked from git or CI" | verified | counts any `source='client'` outcome, including commit-only, which `agg.go` does not count as verified | Reword to "git-checked outcome" (or count only ci/pr/survival). |
| A5 | home, code-mode, normal-mode: "Ondorio checks git and CI days later. No human effort." | automatic for everyone | Only the installed client does this (`settle`). Remote MCP, plain HTTP and `/try` users get self-reported outcomes (weight 0.2) | Qualify: "with the installed client". Add one line under "Use it your way" saying which paths get git/CI checks. |
| A6 | docs commands table, `gen_pages.py` ~323; client `HELP` | import = "Claude Code sessions" | Importer also reads Codex (`--source=claude\|codex\|all`), plus `--all`, `--per-hour` | Update both strings (docs row, HELP line in `ondorio.js`). |
| A7 | root README: "AI coding agents", import section only describes `scripts/import-claude-sessions.js` | | Product is two-mode; `npx ondorio import` is the supported path; `/connect`, `/state`, `/v1/receipts/batch`, 300/h import budget exist | Rewrite intro and the import section; list `/connect` and `/state`; keep the script as "maintainer tool". |
| A8 | `llms-full.txt`, `agents` page: "Limits: 16 KB body, 500 receipts/day" | | Batch endpoint allows 256 KB / 50 items; imported cards have their own 300/h budget; live cards 40/h | Add the batch endpoint and the three budgets to both. |
| A9 | `llms-full.txt` | lists public pages and install | Missing `/connect`, `/state`, `npx ondorio import`, batch endpoint (present in `llms.txt`) | Regenerate `llms-full.txt` from the same source as `llms.txt` so they cannot drift (a 20-line script in `gen_pages.py`). |
| A10 | version strings | | npm 0.5.0, registry 0.5.0, but MCP `serverInfo` 0.3.3 (`mcp.go:113`), agent card 0.3.3 (`web.go:437`), `mcp.json` 0.2.0, OpenAPI 0.2.0 | Define one `version` constant (set from the build) used by serverInfo, agent card, `mcp.json`; bump OpenAPI `info.version` when the API changes (batch added -> 0.3.0). |
| A11 | home: "Under 400 tokens" per preflight | | Only the empty answer was measured (365 bytes, about 100 tokens). A full answer with several model rows and tags is not measured | Measure a populated answer in a test; if over, change to "a few hundred tokens". |
| A12 | docs "Coding agent (Claude Code, Cursor, Codex): `npx ondorio init`" | init wires all three | `init` writes `.mcp.json` (+ `.cursor/mcp.json` if present). It does not configure Codex or VS Code, yet the AGENTS.md block tells the agent to call `ondorio_*` tools, which a Codex agent will not have | See G2. Until fixed: docs say "Claude Code and Cursor"; Codex users use `/connect`. |
| A13 | `/connect` | "Ask the assistant to use Ondorio..." | fine | none (listed because new) |

## B. SEO and discoverability

| # | Finding | Proposal |
|---|---|---|
| B1 | Dynamic pages (`/state`, `/code/...`, `/normal/...`, `/taxonomy`) use the Go template nav: Code mode, Normal mode, Docs, For agents, Trust, Classification, Privacy. It lacks Start, Connect, Try, and the static footer | Make the Go nav match `NAV`/`FOOT` in `gen_pages.py` (one list, exported to the template). |
| B2 | `/leaderboard`, `/leaderboard/{task}`, `/v1/leaderboard` exist and are in OpenAPI, but no page, `llms.txt` or doc mentions them | Decision G4: document, or remove the HTML routes and keep the API. |
| B3 | `llms.txt` and `agents` page list the tools but not tool titles/annotations the directories now read | Fine as is; keep the table in `docs/directory-listings.md` as source of truth. |
| B4 | `normal-mode` domain list omits `other` (taxonomy has it) | Add "other" (one word). |
| B5 | Title and description tags exist for every static page; `/state` has them. Not audited: structured-data validity in Google's rich-results tool | After deploy, run the Rich Results test on `/`, `/start`, `/connect` and fix reported errors. |
| B6 | `robots.txt` disallows `/v1/` and `/mcp` for all bots while `llms.txt` and the OpenAPI file advertise them | Intentional (API is not for crawling); add one comment line saying agents should use `llms.txt`/OpenAPI instead. |

## C. Product gaps (decisions)

| # | Gap | Options | Effort |
|---|---|---|---|
| G1 | Imported coding sessions get at most self-report weight, so a user's whole history cannot reach "verified" | (a) leave; (b) importer also asks git for CI status via `gh` when available and sends `ci_passed` / `pr_merged`; (c) server treats `committed:true` from a client as `wAgent` (0.5) | (b) medium, (c) small but changes trust rules |
| G2 | `init` does not configure Codex or VS Code; the AGENTS.md block assumes MCP tools exist | `init` also writes `.vscode/mcp.json`, and prints (not runs) the Codex config line after we verify its syntax; alternatively the block says "if the ondorio tools are missing, see https://ondorio.com/connect" | small |
| G3 | One person can hold several devices (importer vs daily client: your own machine has two). Independence also counts repos | You declined server change; optional: client migrates `import-state.json` device into `device.json` on first run so one machine = one device | small (client only) |
| G4 | Leaderboard: unclear purpose now that preflight and result pages exist | keep API, drop HTML routes, or document | small |
| G5 | No client-side scrubber, only server-side checks | Add a scrubber for `approach_note` in the client (keys, emails, long hex), or stop the client ever sending notes (already true) and reword A2 | small |
| G6 | `init` has no `--source`/ChatGPT/Claude.ai story; ChatGPT/Claude web users contribute one task at a time | ChatGPT and Claude.ai export importers (need sample files) | medium |
| G7 | MCP-only users (Claude web, ChatGPT) cannot settle outcomes; no reminder to report later | Have `ondorio_receipt` return a `report_back` hint (already says "report the result later") and add outcome prompts to the connector listing text | small |
| G8 | `docs/product-gaps.md` is stale: "Contact address missing" is fixed, token capture now covers Codex | Update the file | trivial |

## D. Suggested order

1. Text-only batch (A1-A9, A13, B1 nav, B4, G8): about one hour, one deploy, no behavior change.
2. Version constant (A10) and populated-answer size test (A11).
3. Decisions: G1, G2, G3, G4, G5.
