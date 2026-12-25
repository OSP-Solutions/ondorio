# Integrations: where Ondorio connects, and what is left

Researched 2026-12-19 from vendor docs. "Verified" = read in the vendor's own docs; "unverified" = not confirmed, so the site says "check your client's docs".

## One URL, no sign-in

`https://ondorio.com/mcp` (streamable HTTP). Read tools are annotated read-only. Write tools take a `device_key` argument, so clients with no header support still work. Copy-paste steps live on https://ondorio.com/connect.

| Client | Path | Status |
|---|---|---|
| Claude (web, desktop) | Settings > Connectors > Add custom connector, "No sign-in" | verified; free plan: 1 custom connector |
| Claude Code | `claude mcp add --transport http ondorio https://ondorio.com/mcp`; plugin via `claude plugin marketplace add OSP-Solutions/ondorio` | verified (plugin files not validated locally: `claude` is not on the dev machine PATH; run `claude plugin validate plugins/ondorio`) |
| ChatGPT web | chatgpt.com/plugins > Add custom MCP server, No authentication | documented for Business, Enterprise, Edu only; personal plans unverified |
| ChatGPT Custom GPT Actions | n/a | retired by OpenAI (actions do not migrate), so no GPT kit |
| VS Code / Copilot | `.vscode/mcp.json` `{"servers":{"ondorio":{"type":"http","url":...}}}`; `init` writes the stdio form when `.vscode` exists | verified |
| Cursor | `.cursor/mcp.json` `{"mcpServers":{"ondorio":{"url":...}}}`; `npx ondorio init` writes it | unverified against docs (format widely used) |
| Codex | `[mcp_servers.ondorio]` with `command = "npx"`, `args = ["-y","ondorio","mcp"]` in `~/.codex/config.toml` (format taken from a real local config.toml; `init` prints it) | stdio form verified locally; remote `url` form unverified |
| Zed, Cline, Continue, JetBrains | see /connect | verified |
| Gemini CLI | replaced by Antigravity CLI (June 2026) | not documented on the site |

## Past-session import (`npx ondorio import`)

| Source | Status |
|---|---|
| Claude Code (`~/.claude/projects`) | shipped 0.4.x |
| Codex (`~/.codex/sessions`) | shipped 0.5.0, tested on 63 real local sessions (`--source=codex`) |
| ChatGPT data export | shipped 0.5.2 (`--chatgpt=<zip\|folder\|json>`), tested on a real 4,661-conversation export (493 in the 400-day window). Everyday cards only: model, active time, local task guess; no tokens, no weight |
| Claude.ai export | NOT built: layout undocumented |
| Cursor | no usable local log format checked |

## Directory submissions (user-side, need the user's account)

- Claude connector directory: https://claude.ai/directory/manage > Submit new > MCP connector. Needs paid plan, docs/privacy URL, support contact, icon, categories, 3+ example prompts, compliance acknowledgements.
- OpenAI plugin directory: platform.openai.com/plugins. Needs verified org, public domain, privacy/company URLs, accurate tool annotations, test prompts.
- Claude Code marketplace: the repo itself (`.claude-plugin/marketplace.json`) once pushed to `main`.

## Next candidates

1. Run `claude plugin validate` on the plugin and install it from a clean profile.
2. Confirm Cursor and Codex config syntax against their docs and drop the "check docs" wording.
3. Submit to the Claude and OpenAI directories.

---

## Directory listing drafts (Claude connectors, OpenAI plugins)

Submit under your own account. Nothing here has been submitted. Re-check each form's current fields before pasting; requirements were read from vendor docs on 2026-12-19.

### Shared facts

- Name: **Ondorio**
- MCP URL: `https://ondorio.com/mcp` (streamable HTTP, no authentication)
- Website: https://ondorio.com · Connect guide: https://ondorio.com/connect · Docs: https://ondorio.com/docs
- Privacy policy: https://ondorio.com/privacy · Source (MIT): https://github.com/OSP-Solutions/ondorio
- Support contact: hello@ondorio.com (the public support and privacy contact)
- Icon: `docs/producthunt/logo-240.png` (also https://ondorio.com/favicon.svg)
- Categories (1-5): Developer tools, Productivity, Data and analytics
- Tools (all annotated; `readOnlyHint` true for preflight, classify, taxonomy; false for receipt, outcome, register; `destructiveHint` false everywhere; `openWorldHint` false):
  `ondorio_preflight` "Look up what worked", `ondorio_classify` "Classify a task", `ondorio_receipt` "Record a finished task", `ondorio_outcome` "Report what happened", `ondorio_register` "Get a device key", `ondorio_taxonomy` "List allowed values". Longest name is 17 characters.

### Short description (about 120 characters)

Ask which models and approaches have actually worked for a task, then record how yours went. Anonymous, no account.

### Long description

Ondorio is outcome data for AI agents. Before a task, the assistant asks what has worked for similar work: which models and approaches held up, with the number of independent contributors behind every figure. After the task it records a receipt made only of enums and numbers (task type, model, size, result). Later it reports what happened: for coding work, git and CI results are checked; for everyday work, whether the result was accepted, edited or reused.

No account or sign-in. Cards are anonymous by default (no key needed); a device key is optional. Receipts have no field for prompts, file or repo names or code. The optional note is free text and is not checked for secrets or personal data. Every result states how many reports back it (from the first one), and a trust layer limits bursts, duplicates and self-reinforcing advice. Open source (MIT).

### Example prompts (Claude asks for at least 3)

1. "Use Ondorio to check what has worked for fixing a bug in a React app before you start."
2. "I just finished drafting a cover letter with this model. Record that it worked, using Ondorio."
3. "Ask Ondorio which model handles database migrations best, and tell me how many people that is based on."
4. "Use Ondorio to classify this task: summarize a long contract and list the risks."

### Claude directory (https://claude.ai/directory/manage, Submit new, MCP connector)

- Needs a paid plan. Server type: remote HTTPS, no OAuth.
- Fields: name, URL above, descriptions above, tool titles and annotations (already served), docs and privacy URLs, support contact, icon, categories, 3+ example prompts, 7 compliance acknowledgements (read each yourself before ticking).
- Reviewer note to paste: "No authentication by design. Write tools are anonymous by default and return a receipt_token for reporting the outcome, so a reviewer can try everything with no account or key. Read tools return data from the first report with its sample size (confidence single_report at n=1); a task type nobody has reported returns confidence none, which is expected, not an error."

### OpenAI plugin directory (platform.openai.com/plugins)

- Needs a verified organization, so this only works from an account that can verify OSP Solutions (or whichever entity owns ondorio.com).
- Fields: name, MCP URL, descriptions, company URL (https://ondorio.com), privacy URL, support contact, accurate tool annotations (served), test prompts (use the four above), authentication: none.
- Write tools will prompt for user confirmation in ChatGPT by design; mention this in the notes so reviewers expect it.
- Documented for Business, Enterprise and Edu; check whether directory listing is open to your plan before spending time.

### Before submitting

- Confirm the support address you want public.
- `curl -s https://ondorio.com/mcp -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' -H 'content-type: application/json'` should show titles and annotations (it does as of 0.5.0).
