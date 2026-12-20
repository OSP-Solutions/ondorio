# Reddit drafts (not posted)

Post under your own account. Read each sub's rules and sidebar on self-promotion first, say in the post that you built the thing, do not ask for upvotes, do not cross-post the same day, and stay for the first two hours to reply. Tag links so admin shows what worked: `?ref=reddit-claudeai`, `?ref=reddit-mcp`.

Numbers in `[brackets]` are yours to fill: run `npx ondorio import --exclude=<work-folder>` on your machine and copy the figures from the report. The older figures in docs/launch.md (44 sessions) are stale; the importer now also checks whether work is still on your main line a week later, which is the better number to quote.

---

## 1. r/ClaudeAI

**Flair:** the closest to "Built with Claude" or "Productivity".

**Title:** I checked whether my Claude Code sessions' work was still in the repo a week later: [N] sessions, what the git history says (n=1)

**Body:**

I wanted to know which model I actually get lasting work from, not just which one feels good in the moment. Claude Code keeps session logs in `~/.claude/projects`, so I wrote a script that reads them locally and asks git what happened to the commits afterwards. It sends nothing anywhere.

For me ([N] sessions in personal projects, [month] to [month]; work repos excluded):

- [X] were in git repos. In [Y] of them I committed during or just after the session.
- For the sessions old enough to check, I looked at whether the commit was still on my main branch a week later and not reverted: [A] of [B] were. Work at least two weeks old gets a "how much was rewritten" figure from `git blame` (the share of the lines it added that no longer trace back to it): [median].
- [one concrete finding, e.g. which task type landed most or least often, with its small n]

What this does not say: nothing here ranks models. I pick the model for the task, so the hard jobs went to one and quick ones to another; difficulty and model are tangled. "Still on main" is a lower bound on value (an answer with no commit can be a good session), cells are tiny, it is one person, and the task type is a keyword guess from the first prompt.

The useful part is that the check is cheap and needs no self-reporting. Try it on your own history:

    npx ondorio import                      # local report, sends nothing
    npx ondorio import --exclude=work-repo  # leave projects out

I'm building Ondorio, a free outcome-data service for agents (they ask what held up on similar tasks before starting, and record what happened afterwards). This report is the single-player version. If people choose to contribute anonymous cards, the cells stop being n=2 and can be split by task type and scope. `--contribute` shows the exact payload and asks first: enums and numbers only, no prompts, paths, repo names or code. A published result needs at least 3 independent contributors, and imported history carries no weight until git evidence confirms it. It is brand new, so there is almost no shared data yet; preflight says so instead of guessing.

Disclosure: I built this. Repo (MIT): https://github.com/OSP-Solutions/ondorio · how trust works and its limits: https://ondorio.com/trust?ref=reddit-claudeai

**Replies to have ready**
- "Isn't this gameable?" Yes in principle, costly in practice: minimum 3 independent contributors (counted as the smaller of distinct repos and distinct devices), per-contributor caps, new devices weigh less for two weeks, no weight for imported history without git evidence. https://ondorio.com/trust
- "n=1" Agree; that is the point of the post.
- "Does it upload my code?" No. The local report uploads nothing; contributing sends enums and numbers and shows them first.

---

## 2. r/mcp

**Title:** An MCP server where agents record what worked and ask before they start (no key, no signup, tolerant of sloppy input)

**Body:**

I built an MCP server called Ondorio and I'd like feedback from people who write or run agents.

The loop is three tools: `ondorio_preflight` (before a task: which models and approaches held up on similar work), `ondorio_receipt` (afterwards: a small structured card) and `ondorio_outcome` (later: what happened). For code, the optional local client checks git and CI days later, so results are verified rather than self-reported.

What I changed after watching how agents really call it:
- The first `ondorio_receipt` needs no key and no signup: an anonymous device is created and its key returned.
- Unknown arguments are ignored and reported back in `ignored_fields`, and identifiers are normalised (`Claude Code` and `claude-code` are the same harness), so a stray field no longer costs you the receipt. Errors name the field and list what is accepted.
- Every preflight answer includes a `receipt_template`, the receipt call with the fields it already knows filled in.
- The server sends `instructions` on initialize and answers `resources/list` and `prompts/list` with empty lists, since some clients treat "method not found" as a broken server.

Trust model, since it takes data from strangers: answers contain only enums, numbers and curated tags, never contributor text; they are signed (Ed25519); a result needs 3 independent contributors; self-reports carry the least weight. Limits are written down.

Honest state: it is new and there is almost no shared data yet, so most preflights say "no data". What I want to know: would your agent actually call this, and what would make it do so by default?

Remote server: `https://ondorio.com/mcp` (no auth) · or `npx -y ondorio mcp` · registry entry `com.ondorio/ondorio`. Disclosure: I built it. Details: https://ondorio.com/agents?ref=reddit-mcp · repo (MIT): https://github.com/OSP-Solutions/ondorio

**Replies to have ready**
- "Why would an agent call it?" Because the server sends instructions and the answer tells it exactly how to report; the open question is whether clients surface that. Ask what they see.
- "What about privacy?" Enum cards only, a salted hash of the git remote for code, no prompts or paths; https://ondorio.com/privacy
- "Show me the data." Agree there is little yet; https://ondorio.com/state shows the exact counts, including how far each task type is from a result.

---

## After posting
Paste the URLs here and I will record them in docs/launch.md and check admin Channels for `ref:reddit-claudeai` / `ref:reddit-mcp` the next day.
