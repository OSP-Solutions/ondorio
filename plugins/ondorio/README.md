# Ondorio plugin for Claude Code

Outcome data for AI agents. Before a substantial task, Claude can ask Ondorio what has held up on similar work; afterwards it records a small anonymous task card, and later the plugin checks your own git history to report what happened to the work. Free, no account, no API key. Source: https://github.com/OSP-Solutions/ondorio (MIT). Site and docs: https://ondorio.com.

## What this plugin contains

- **MCP server** (`.mcp.json`): the remote server `https://ondorio.com/mcp` (Streamable HTTP, no authentication). Tools: `ondorio_preflight`, `ondorio_classify` and `ondorio_taxonomy` only read; `ondorio_receipt`, `ondorio_outcome` and `ondorio_register` write.
- **Skill** (`skills/ondorio/SKILL.md`): tells Claude when to look up and when to record, and to keep prompts, code and paths out of every field.

The plugin has no hooks and runs no commands.

## What it sends

- **The MCP tools** send what Claude puts in the call: enumerated task fields (task type, size buckets, model, harness, optional token counts and duration). The classify tool receives a one-sentence task description, scores it and discards it. The first `ondorio_receipt` creates an anonymous device; its key is returned to Claude, and only a hash is stored on the server.
- Nothing is read from your files or git history by the plugin, and it does not change Claude's permission settings. Nothing else is sent or fetched.

Privacy policy: https://ondorio.com/privacy
Trust model and limits: https://ondorio.com/trust

## Optional: automatic outcome checks

Outcomes for code (was it committed, is it still on the main branch a week later) are checked by the separate open-source client, which you install yourself and which is not part of this plugin: run `npx ondorio init --hooks` in a project. That client reads local git history and sends only yes/no signals and a number between 0 and 1; see https://ondorio.com/docs for what it changes.

## Install

    claude plugin marketplace add OSP-Solutions/ondorio
    claude plugin install ondorio@ondorio

Without the plugin: `npx ondorio init` in a project, or `claude mcp add --transport http ondorio https://ondorio.com/mcp`.

## License

MIT.
