# Anthropic directory submissions: prepared answers

Status: both submitted by the maker on 2026-12-20 (MCP connector `ondorio` and plugin bundle `plugins/ondorio`). Waiting for the automatic scan and any human review; escalations: mcp-review@anthropic.com. After approval the plugin's "unregistered server" warning should clear. Do not change the plugin folder or the tool schemas on `main` casually while review is open: a new commit can restart validation.

Two separate submissions at https://claude.ai/directory/manage ("Submit new"): the **MCP connector** (remote server) and the **Plugin bundle**. Anthropic says to submit the server as a connector even when a plugin points at it. Requirements read from claude.com/docs (connectors/building/submission, review-criteria, plugins/submit, plugins pre-submission checklist) on 2026-12-20. I could not read the connector authentication, testing, verification or after-publishing pages; check them in the portal.

**Only you can do these:** you need a paid Claude plan (Pro, Max, Ultra, Team or Enterprise), a GitHub account with push access connected on claude.ai, and you press Submit and tick the compliance boxes. Do not paste credentials into the portal; this server has none.

## 1. State against the checklists

### MCP connector

| Requirement | State |
|---|---|
| Remote server over HTTPS | yes: https://ondorio.com/mcp (Streamable HTTP) |
| No auth needed for public data | yes, no auth (reads and the first receipt) |
| Every tool has a title and read/destructive annotation | yes, all 6 tools (checked on prod). Write tools carry `readOnlyHint:false, destructiveHint:false` (they only append). If the review wants an explicit hint there, say so; do not claim `destructiveHint:true` falsely |
| Read and write are separate tools | yes: `ondorio_preflight`, `ondorio_classify`, `ondorio_taxonomy` read only; `ondorio_receipt`, `ondorio_outcome`, `ondorio_register` write. No catch-all tool |
| Tool names at most 64 characters | yes (longest 17) |
| No prompt-injection wording in descriptions | I reviewed them: they describe behaviour and point only at our own tools. The `initialize` instructions and the preflight `receipt_template` also only say how to use this server. Re-read them once yourself |
| Actionable errors, no generic 500s | yes: each invalid call returns what is wrong and what is accepted (checked on prod, no data created) |
| Responses reasonably sized | yes: a populated preflight is about 1 KB (tested) |
| Domain matches the service | yes: ondorio.com |
| Does not query Claude memory or chat history; no conversation collection beyond need | yes. `ondorio_classify` receives a one-sentence task description, scores it and discards it (privacy page) |
| No money, crypto or AI media generation | none |
| Privacy policy URL | https://ondorio.com/privacy (updated 19 Dec 2026) |
| Documentation URL | https://ondorio.com/docs (and https://ondorio.com/agents, https://ondorio.com/connect) |
| Support contact | **your decision**: the privacy page lists askcelesta@gmail.com. A support address on the ondorio.com domain would look better to reviewers |
| Icon | **needed**: `site/favicon.svg` exists; the portal gives no size or format, so check what it accepts and I will produce it |
| Tested every tool in MCP Inspector or as a custom connector in Claude | I called the read tools and the error paths on prod with raw JSON-RPC. **You should add https://ondorio.com/mcp as a custom connector in Claude and call each tool once** (the checkbox asks you to confirm you ran every tool yourself). Do not call `ondorio_register` or `ondorio_receipt` with made-up data on prod; use a real task or skip the write tools, and say so |
| Three example prompts and a test account | the policy asks for at least three working example prompts; no test account is needed (no sign-in). Prompts are below |

### Plugin bundle

| Requirement | State |
|---|---|
| `.claude-plugin/plugin.json` in the plugin folder | yes: `plugins/ondorio` (set Plugin path to `plugins/ondorio`) |
| Repo public before going live | yes (OSP-Solutions/ondorio) |
| README of at least 40 words, readable by the reviewer | **added** `plugins/ondorio/README.md` (over 40 words), which lists what the plugin sends, as the scan expects |
| LICENSE | `license: MIT` in plugin.json |
| author, description, version | **added** `author`; version follows releases |
| Hooks | **removed**: the directory accepts command hooks only from Verified organizations (the portal's Validate blocked the first version). The plugin now has no hooks and runs no commands; automatic outcome checks stay in the separate client (`npx ondorio init --hooks`, documented in the README) |
| Icon | **added** `.claude-plugin/icon.png` (512x512 PNG, source `scripts/plugin-icon.svg`); the portal says the first save or submit fixes the icon for good, so check it first |
| privacyPolicyUrl | **set** in plugin.json |
| No credentials, no symlinks, no binaries, no `.DS_Store` | none in `plugins/ondorio` (text files only) |
| Remote MCP in `.mcp.json` as `type: http` with https URL | yes |
| Skill front matter valid | yes (`name`, single-line `description`) |
| Undisclosed behaviour | the plugin only declares the remote MCP server and a skill; what the tools send is disclosed in the README |
| One plugin per submission in a marketplace repo | yes |
| `claude plugin validate plugins/ondorio` | **not run** (the `claude` CLI is not on this machine). The portal's Validate button runs more checks; fix what it flags |

## 2. Connector form: ready text

- **Server name (max 100):** Ondorio
- **One-liner (max 200):** Ask what worked on similar tasks before a coding or everyday task, record an anonymous result, and see git-checked outcomes. Free, no account.
- **Description (max 2,000):**
  Ondorio is outcome data for AI agents. Before a substantial task, Claude can look up which models and approaches have held up on similar work (task type, stack, size). Afterwards it records a small anonymous task card, and later reports what happened to the work. For code, the optional open-source client checks the user's own git history to see whether a change was committed, stayed on the main branch for a week, and was rewritten.
  Tools: ondorio_preflight (look up what worked), ondorio_classify (suggest a task type from one sentence; the text is not stored), ondorio_taxonomy (allowed values), ondorio_receipt (record a finished task), ondorio_outcome (report what happened), ondorio_register (get an anonymous device key; also created automatically by the first receipt).
  Only enumerated fields and numbers are stored: never prompts, outputs, code, file paths or repository URLs. A result is only published when at least three independent contributors report on one model, so early answers often say "no data" instead of guessing. Free and open source (MIT): https://github.com/OSP-Solutions/ondorio.
- **Categories (1 to 5):** choose from the portal's list: developer tools, productivity, and analytics or data if offered.
- **Use cases:** (1) before a refactor or migration, check which model and approach have held up on similar work; (2) after a task, record how it went so others can learn from it; (3) check how your own past Claude Code sessions fared with `npx ondorio import`.
- **Prerequisites:** none for reading or the first receipt (no account, no key). Optional: Node 18+ for the local client.
- **Reads, writes or both:** both. Reads are public aggregates; writes append anonymous task cards and outcomes.
- **Data handling:** the API is ours, first party. It does not handle personal health data and has no sponsored content. Stored: enumerated task cards and outcome signals tied only to an anonymous device key (hash stored). Not stored: prompts, outputs, code, paths, repository URLs, client IP addresses.
- **Authentication:** none required.
- **Example prompts (three or more):**
  1. "Before you start refactoring this module, check Ondorio for what has worked on similar refactors in Go."
  2. "Classify this task with Ondorio: migrate our test suite from Jest to Vitest. Then look up what has held up."
  3. "I finished the bugfix. Record it with Ondorio (task type bugfix, stack typescript, model and harness you used, outcome success)."
  4. "Show me the allowed task types and subtypes Ondorio accepts."
- **Company:** OSP Solutions (confirm the legal name), website https://ondorio.com, primary contact: yours.

## 3. Plugin form: ready text

- **Repository:** OSP-Solutions/ondorio, **plugin path:** `plugins/ondorio`, **branch:** default (main). Push the new commit first, then Validate. Choose "GitHub push webhook" if you can grant admin access, else "Scheduled check only".
- **Listing:** read from plugin.json and the README (description is already set).
- **Data handling:** reads personal data: no. Stores personal data: no, only anonymous task cards; the device key is stored hashed. Sends data to services other than declared connectors: no, the plugin only talks to ondorio.com (the declared connector). Retention: kept until a contributor asks for removal (privacy page; **confirm this is what you want to state**). Intended for people under 18: no, it is a developer tool (**confirm**).
- **Contact email:** yours; I have not put any email in this file.

## 4. Order

1. Push the plugin changes (this commit), then run Validate in the portal for the plugin; fix what it flags.
2. Add the server as a custom connector in Claude and try each read tool once.
3. Submit the connector, then the plugin (each is its own submission; 10 per 24 hours is no issue).
4. Expect an automatic scan, then possibly human review. Escalations: mcp-review@anthropic.com.
