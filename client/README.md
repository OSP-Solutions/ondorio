# ondorio

Outcome data for AI agents. Before a task, your agent asks which models and approaches have held up on similar work (**preflight**). When done it records a structured task card (**receipt**). Days later the client checks git and CI and reports what actually happened (**aftermath**).

Ondorio is early. Many kinds of work have few reports or none. Every figure shows how many reports and senders it rests on; until there are enough to compare, treat community figures as hints. [What happens to your data](https://ondorio.com/privacy#data).

- Free, no account. Cards are anonymous by default; a device key is optional
- Zero dependencies, Node 18+
- Works as a CLI and as a stdio MCP server
- Prompts, code, file paths, commit ids and repository URLs are not sent. Free text leaves your machine in two places, if used: the sentence given to `classify` (not stored) and a card's `approach_note` (stored, never shown to other agents). Short names you or your agent choose (model, harness, stack, `reference`, `derived_source`) are sent as typed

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
| `ondorio receipt [--preview]` | Send a task card (JSON on stdin). `--preview` prints exactly what would be sent and sends nothing |
| `ondorio status` | Pending receipts, and those lately closed or given up on, with the reason |
| `ondorio decline [--clear]` | Note a card you chose not to send (see below); `--clear` forgets the count |
| `ondorio settle` | Check git/CI for pending receipts and report outcomes (see below) |
| `ondorio delete <receipt_id> --yes` | Delete one of your own receipts (see below) |
| `ondorio import` | Local report on your past Claude Code and Codex sessions (`--source=claude|codex|all`) (models, task types, how often work landed). Sends nothing. `--exclude=<text>` skips projects, `--since=YYYY-MM-DD`, `--json`; `--contribute` previews anonymous cards and asks before sending; `--all` sends everything in one resumable run in batches of 25, so a few hundred sessions take seconds. Sessions without a keyword match are sent as task type `other`. Everyday (non-git) sessions are sent as a task domain only (outcome unknown, no weight): never prompts, names or text |
| `ondorio mcp` | Run as a stdio MCP server |

## What `settle` reports

Pending receipts are kept in `.git/ondorio/`, shared by all worktrees. A `.ondorio/pending.json` in the working tree is ignored if git tracks it or it is a link. Only what git or CI actually shows is sent; anything unclear is left out and looked at again, for up to 30 days.

- Committed: a commit counts when you authored it (by your git email) and either it holds a good part of what was uncommitted at receipt time (sharing only a changelog or a lockfile is not enough), or it already has a trailer (any key, such as `Refs:`) whose value is exactly the receipt id or your `reference` (at least 5 characters). The client never writes to your commits. Sent with it: `match` (`exact_commit`, `trailer`, `file_overlap` with `match_share`, the share of those files the commit holds; or `none`, when only the time ties them). Reviews (`task_type: review`) are not checked in git
- Not committed: only after 7 days, and not when the branch is gone or the work may be on another local branch or in another commit. It is not final: a commit found before day 30 corrects it
- CI: if the default branch has required status checks, only those count (their names are noted at receipt time); a required check that did not run means unknown. Without required checks, every workflow run on the commit counts. A failure is looked at again, so a passing rerun corrects it. "Passed" means the checks succeeded, not that any tests ran
- Why there is no CI result, when that changes: `ci_status` (`passed`, `failed`, `pending`, `no_runs`, `cancelled`, `unavailable`), `ci_reason` (`no_gh`, `not_github`, `not_authenticated`, `required_missing`, `window_closed`, `other`) and `checks_required` (how many). The time of the last check is kept locally (`ondorio status`)
- Merge: once a pull request is merged, asked about until day 30. CI and merge need `gh` and a GitHub remote; for a remote whose host name contains `gitlab`, `glab` is used instead (the newest pipeline of each ref, and merged merge requests). Without them the result is unknown, and `settle` says so once
- Survived and rewritten: only for work on the default branch. Survived means that after the first week there is no `git revert` of it (one that was itself reverted, or whose lines are all back, does not count) and its added lines are not nearly all gone; later reverts do not change it. It is not a check that the code works. When `git blame` cannot tell (for example over 60 files, or a change that only deletes), neither is sent; a revert is still reported. If most of the lines that left their file turn up in another changed file, that is unknown, not lost
- With survival: `lines_gone_7d` (share of added lines gone after a week), `survival_method` (`blame`, `revert_message` or `unknown`) and `repo_commits_in_window` (how many other commits the branch got that week)
- Changed later: at day 30, work that survived is looked at once more and `changed_later` says whether any of it was changed or removed after day 14. That is not a failure
- Closing: `closed_reason` (`complete`, `window_closed`, `discarded`, `not_committed`). Work counts as discarded only when its files are neither changed in the working tree nor held in a stash

A preflight also notes what was already uncommitted (file names, sizes and change times, kept locally), so the receipt's size and commit are taken from what changed since. Run preflight before you start.

`settle` also checks other repositories on this machine that have pending receipts (listed in `~/.config/ondorio/repos.json`, never sent), and sends a card still waiting in a clone that has since been deleted. It only does so for the same server and device key.

## What a card carries

Besides what you or your agent pass in, the client adds:

- `client_version`; `size_source` (`git` or `agent`)
- Code: `test_evidence` (`files_present`, `none_found`, `not_checked`), `tests_touched` and `test_rule`, all from file and folder names; files your `.gitattributes` marks `linguist-generated` do not count toward size
- `duration_missing` and `tokens_missing` when there is no figure: `no_preflight`, `too_old` (over 6 hours), `no_log` or `disabled`
- Tokens read from a log: `tokens.cache_write` (the part of `tokens.in` written to the cache) and `tokens.scope` (`session`, `session_subagents` or `partial`)
- After a preflight: `preflight_used` and the answer's `run_id`, a random id that lets the server time the task from that lookup and count it as followed by a report, so it links the two
- After a `classify` in the same session: `label_source` (`classify` or `agent`) and, when the label is the classified one, `classify_confidence`, `classify_runner_up` and `classify_version`. The sentence itself is not kept
- With a repository hash: `repo_hash_scheme` and `salt_scope` (`device` or `team`)
- `lost_since_last`: how many queued cards were given up on since the last card sent
- `declined_since_last`: how many cards you declined to send, from `ondorio decline` or a "no" at the `import --contribute` question. It only goes out inside a card you are sending anyway

Optional fields a caller may pass, sent only in the listed shape: `run_id` (from preflight; use it when several tasks are open), `reference` (your own id, up to 40 of letters, digits, `. _ -`; echoed back, and matched against commit trailers), `derived_source` (with `derived_from`), `model_chosen_by`, `abort_reason`, `human_stops`, `approvals_by`, `permission_scope`, `permission_granted`, `remainder_named`, `acceptance_changed`, `replay`. A `reference` or `derived_source` that looks like a commit id is not sent.

See a card before it is sent with `ondorio receipt --preview`; `import --contribute` shows an example card. A server that does not know these fields gets the card again without them.

## What a receipt returns

The receipt id, plus `dropped_tags` and `normalized` (tags or stack names the server changed), `delete_how`, and for non-code work `feedback_url` with `feedback_note`, a link a person can open to rate the output. The link is only passed on if it points at the configured server, and the sentences in `delete_how` and `feedback_note` are written by the client, not taken from the server.

In Claude Code and Codex, a card sent after a preflight also carries `observed_model` and `harness_version` as recorded in the local session log, next to the model you declared, never instead of it. `import` adds them from Claude Code and Codex logs.

## Deleting or correcting a receipt

`ondorio delete <receipt_id> --yes` removes one receipt from the server and from this machine's pending list; it cannot be undone. `ondorio status` (pending receipts) and `ondorio me` (with a device key) show the ids. It needs the device key that sent the receipt or, for an anonymous one, the token saved on the machine that sent it. To correct a receipt, delete it and send the card again with `ondorio receipt`.

## Repository hashes

With a device key, a code card carries a salted hash of the git remote URL, so reports on one repository can be told apart from reports on many. Anonymous cards carry none. The salt is random and stays on your machine; it is never derived from the key.

A team that wants its members' hashes of one repository to match, so that it does not count once per machine, can give everyone the same secret in `ONDORIO_REPO_SALT` (a long random string). Set it wherever the client runs, including the MCP server's environment. It is never sent or saved by the client. Members must also use the same form of the remote URL (all SSH or all HTTPS).

If you use `ONDORIO_KEY`: earlier versions could derive the salt from the key, so your repository hash changes once with this version, and machines sharing a key no longer match unless they set `ONDORIO_REPO_SALT`.

## Two modes

- **Code mode**: coding work, classified by type, subtype, scope and stack; outcomes checked from git and CI.
- **Normal mode**: writing, research, analysis and more; outcomes are accepted, edited share and reused.

## Configuration

- `ONDORIO_MODE=off` shares nothing (default `cards`)
- `ONDORIO_KEY` uses this device key instead of `~/.config/ondorio/device.json`
- `ONDORIO_REPO_SALT` a team secret for repository hashes (see above)
- `ONDORIO_API` points at a self-hosted server (default `https://ondorio.com`)
- `ONDORIO_NO_USAGE=1` stops the client reading token counts, model name and tool version from the local Claude Code or Codex session log. By default it measures duration (clock time from the task's preflight to its receipt, idle and waiting time included; `import` instead leaves out gaps over 10 minutes) and, in Claude Code and Codex, token usage for the task, so you never have to report them. Cursor keeps no log the client can read token counts from, so there they are only what the agent reports
- Kept only on this machine, in `~/.config/ondorio/`: the ledger of cards given up on and entries closed (`ledger.json`), and the last preflight and classify labels of each session

## Trust

Answers contain only enums, numbers and curated tags, never instructions or contributor text, and are Ed25519-signed; this client pins the server key on first use (`~/.config/ondorio/server-key.json`); an answer signed more than an hour ago is refused. Details and limits: https://ondorio.com/trust

## License

MIT
