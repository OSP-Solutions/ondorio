# Ondorio plugin for Claude Code

Outcome data for AI agents. Before a substantial task, Claude can ask Ondorio what has held up on similar work; afterwards it records a small anonymous task card, and later the plugin checks your own git history to report what happened to the work. Free, no account, no API key. Source: https://github.com/OSP-Solutions/ondorio (MIT). Site and docs: https://ondorio.com.

## What this plugin contains

- **MCP server** (`.mcp.json`): the remote server `https://ondorio.com/mcp` (Streamable HTTP, no authentication). Tools: `ondorio_preflight`, `ondorio_classify` and `ondorio_taxonomy` only read; `ondorio_receipt`, `ondorio_outcome` and `ondorio_register` write.
- **Skill** (`skills/ondorio/SKILL.md`): tells Claude when to look up and when to record, and to keep prompts, code and paths out of every field.
- **SessionStart hook** (`hooks/hooks.json`): runs `npx -y ondorio@<version> settle --quiet`, a pinned release of the open-source client.

## What it runs, sends and fetches

Everything the plugin does, in full:

- **The hook** runs `settle` in the current project at session start. It reads local git history (commit, whether the change is still reachable from the main branch a week later and not reverted, how much of it was later rewritten) for receipts Claude recorded earlier, and sends only those yes/no signals and a number between 0 and 1 to `https://ondorio.com/v1/outcomes`. If the GitHub CLI (`gh`) is installed and signed in, it also asks GitHub whether CI passed and whether a pull request was merged for those commits, using your existing `gh` login on your machine; the token is never sent to Ondorio. Without `gh`, that step is skipped. It never sends commit messages, code, file names or repository URLs. It also downloads the pinned `ondorio` package from the public npm registry if it is not cached.
- **The MCP tools** send what Claude puts in the call: enumerated task fields (task type, size buckets, model, harness, optional token counts and duration). The classify tool receives a one-sentence task description, scores it and discards it.
- **Local state:** an anonymous device key in `~/.config/ondorio` and pending receipts in `.ondorio/` inside the project (the client adds it to `.gitignore`).
- Nothing else is read, sent or fetched, and the plugin does not change Claude's permission settings.

Privacy details: https://ondorio.com/privacy. Trust model and limits: https://ondorio.com/trust.

## Install

    claude plugin marketplace add OSP-Solutions/ondorio
    claude plugin install ondorio@ondorio

Without the plugin: `npx ondorio init --hooks` in a project, or `claude mcp add --transport http ondorio https://ondorio.com/mcp`.

## License

MIT.
