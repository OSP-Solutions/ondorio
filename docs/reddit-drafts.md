# Reddit drafts (not posted)

Post under your own account. Read each sub's rules and sidebar on self-promotion first, say in the post that you built the thing, do not ask for upvotes, do not cross-post the same day, and stay for the first two hours to reply. Tag links so admin shows what worked: `?ref=reddit-claudeai`, `?ref=reddit-mcp`.

Numbers in `[brackets]` are yours to fill: run `npx ondorio import --exclude=<work-folder>` on your machine and copy the figures from the report. The older figures in docs/launch.md (44 sessions) are stale; the importer now also checks whether work is still on your main line a week later, which is the better number to quote.

---

## 1. r/ClaudeAI (ask for users and contributors)

Written against the sub's 12 rules (read 2026-12-20). The one that decides the shape is **rule 7, "Showcase your project in a way that helps educate and inspire others"**: so the post teaches something first (how to check whether an agent's work actually held up, and where that goes wrong) and the ask for users and contributors comes second and stays modest. Rule by rule:

- **7 (showcase):** the method and its pitfalls are the content; the tool is how you try it.
- **2 relevant / 3 constructive:** about Claude Code work, no jabs at anyone, no competitor comparison (rule 6 would demand evidence).
- **9 flair:** pick the project/showcase flair the sub offers when you submit.
- **10 upvotes:** no asks, no sharing the link to get votes.
- **11 stay grounded:** no claims beyond what exists: it says plainly there is little shared data yet and that nothing ranks models.
- **12 Reddit-compliant:** it discloses you built it; Reddit's own rules expect self-promotion to be a small share of your activity, so if this account mostly posts about Ondorio, comment on other people's threads first. Do not cross-post it the same day.
- **4 megathreads:** this is not a performance or bug complaint, so a normal post is right. If a moderator removes it or points you to a projects thread, repost there; don't argue.

**Title:** How I check whether Claude Code's work actually held up (git, not vibes), and a free tool to try it on your own history

**Body:**

I wanted to know which model and which way of working gives me changes that are still there a week later, not just sessions that felt good. Here is the method, what it can and cannot tell you, and the free tool I built around it. Disclosure: I'm the developer.

**The method (you can do this by hand)**
1. Claude Code keeps session logs in `~/.claude/projects`. Each has a model, timestamps, token counts and the working directory.
2. Ask git, in that directory, what happened around the session: did a commit land, is it still reachable from your main branch a week later, was it reverted, how much of what it added is still attributed to it two weeks on (`git blame` at that snapshot).
3. Group by model and task type. Tiny cells are noise; show the n next to every figure.

**Pitfalls I hit**
- *Counting deleted lines overstates rewriting* in busy files, because it counts every removed line, not only yours. Blame at a fixed snapshot is fairer.
- *Squash-merges and unmerged branches* hide the original commit, so "unknown" must never be counted as "lost".
- *Model and task are tangled*: you give the hard jobs to one model and the quick ones to another, so a table of "landed work by model" ranks your habits, not the models.
- *"No commit" is not failure*: many good sessions end with an answer.

**The tool** (Ondorio, free, MIT): `npx ondorio import` does the above on your machine and prints a report. It sends nothing. Skip projects with `--exclude=<folder>`.

**If you want to help, and only if you're comfortable:** the point of the project is to combine many people's results by task type, which one person's history cannot do.
- `--contribute` shows the exact anonymous cards first and asks before sending: enums and numbers only (task type, model, size buckets, rounded date, git-checked outcomes, a salted hash of the repo remote). No prompts, code, paths, repo names or commit messages.
- A result is published only when at least 3 independent contributors report on one model, and imported history carries no weight until git evidence confirms it.
- `npx ondorio me` shows what happened to your own data: which receipts count and why not.

State of things: it's new and there is almost no shared data yet, so most questions get "no data" rather than a guess; https://ondorio.com/state shows the exact counts. I'd value feedback on three things: is any field in the card something you wouldn't send, what would make you run it, and are the task types (https://ondorio.com/taxonomy) sensible?

Repo: https://github.com/OSP-Solutions/ondorio · trust model and its limits: https://ondorio.com/trust?ref=reddit-claudeai

**Replies to have ready**
- "What exactly is sent?" Only the card `--contribute` previews, after you say yes. https://ondorio.com/privacy
- "Isn't this gameable?" Possible but costly: 3 independent contributors (the smaller of distinct repos and distinct devices), per-contributor caps, new devices weigh less for two weeks, imported history has no weight without git evidence. https://ondorio.com/trust
- "Show me the data." Little yet, and the post says so.
- "Is this just an ad?" Say plainly: the method works without the tool, the tool is free and open, and you are asking for feedback.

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
r/ClaudeAI: posted 2026-12-20 (URL: add here). Check admin Channels for `ref:reddit-claudeai` on 2026-12-21 and 2026-12-22.
r/mcp: not posted yet.

Paste the URLs here and I will record them in docs/launch.md and check admin Channels for `ref:reddit-claudeai` / `ref:reddit-mcp` the next day.
