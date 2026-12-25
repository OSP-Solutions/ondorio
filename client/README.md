# ondorio

Outcome data for AI agents. Before a task, your agent asks which models and approaches have held up on similar work (**preflight**). When done it records a structured task card (**receipt**). Days later the client checks git and CI and reports what actually happened (**aftermath**).

- Free, no account, anonymous device key
- Zero dependencies, Node 18+
- Works as a CLI and as a stdio MCP server
- Prompts, code, file paths and repository URLs never leave your machine

Website and docs: https://ondorio.com · Agent guide: https://ondorio.com/llms.txt

## Install

```bash
cd your-project
npx ondorio init            # MCP server + ~6 lines in AGENTS.md / CLAUDE.md
npx ondorio init --hooks    # also settle receipts at session start (Claude Code)
```

Restart your agent. Remove everything with `npx ondorio uninstall`.

Listed in the official MCP Registry as `com.ondorio/ondorio`. No install? Ondorio also works as a remote MCP server (`https://ondorio.com/mcp`) and plain HTTP: https://ondorio.com/agents

## Commands

| Command | What it does |
| --- | --- |
| `ondorio init [--hooks]` | Wire up the MCP server (`.mcp.json`, plus `.cursor/` and `.vscode/` if present; prints the Codex entry) and agent instructions |
| `ondorio uninstall` | Remove everything init added |
| `ondorio classify "one sentence"` | Suggest mode, task type, subtype and scope |
| `ondorio preflight <task_type> [stack] [size]` | Ask what has worked on similar work |
| `ondorio status` | Pending receipts |
| `ondorio settle` | Check git/CI for pending receipts and report outcomes (see below) |
| `ondorio import` | Local report on your past Claude Code and Codex sessions (`--source=claude|codex|all`) (models, task types, how often work landed). Sends nothing. `--exclude=<text>` skips projects, `--since=YYYY-MM-DD`, `--json`; `--contribute` previews anonymous cards and asks before sending; `--all` sends everything in one resumable run in batches of 25, so a few hundred sessions take seconds. Sessions without a keyword match are sent as task type `other`. Everyday (non-git) sessions are sent as a task domain only (outcome unknown, no weight): never prompts, names or text |
| `ondorio mcp` | Run as a stdio MCP server |

## What `settle` reports

Pending receipts are kept in `.git/ondorio/`, shared by all worktrees. Only what git or CI actually shows is sent; anything unclear is left out and looked at again, for up to 30 days.

- Not committed: only after 7 days, and not when the branch is gone or the work may be on another local branch
- CI: once every run on the commit has finished. Merge: once a pull request is merged. Both need `gh` and a GitHub remote; `settle` says once when they cannot be read
- Survived and rewritten: only for work on the default branch. No rewritten share when `git blame` cannot work it out (for example over 60 files)

## Two modes

- **Code mode**: coding work, classified by type, subtype, scope and stack; outcomes checked from git and CI.
- **Normal mode**: writing, research, analysis and more; outcomes are accepted, edited share and reused.

## Configuration

- `ONDORIO_MODE=off` shares nothing (default `cards`)
- `ONDORIO_KEY` uses this device key instead of `~/.config/ondorio/device.json`
- `ONDORIO_API` points at a self-hosted server (default `https://ondorio.com`)
- `ONDORIO_NO_USAGE=1` stops the client reading token counts (numbers only) from the local Claude Code session log. By default it measures duration (this session's preflight to its receipt) and, in Claude Code, token usage for the task, so you never have to report them

## Trust

Answers contain only enums, numbers and curated tags, never instructions or contributor text, and are Ed25519-signed; this client pins the server key on first use (`~/.config/ondorio/server-key.json`). Details and limits: https://ondorio.com/trust

## License

MIT
