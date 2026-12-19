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
| ChatGPT data export | NOT built: `conversations.json` is undocumented. Needs a real export from a user to code against. No tokens or git in it, so cards would be everyday-only with a model name |
| Claude.ai export | NOT built: layout undocumented |
| Cursor | no usable local log format checked |

## Directory submissions (user-side, need the user's account)

- Claude connector directory: https://claude.ai/directory/manage > Submit new > MCP connector. Needs paid plan, docs/privacy URL, support contact, icon, categories, 3+ example prompts, compliance acknowledgements.
- OpenAI plugin directory: platform.openai.com/plugins. Needs verified org, public domain, privacy/company URLs, accurate tool annotations, test prompts.
- Claude Code marketplace: the repo itself (`.claude-plugin/marketplace.json`) once pushed to `main`.

## Next candidates

1. Run `claude plugin validate` on the plugin and install it from a clean profile.
2. Get a ChatGPT export from a willing user, then write the importer.
3. Confirm Cursor and Codex config syntax against their docs and drop the "check docs" wording.
4. Submit to the Claude and OpenAI directories.
