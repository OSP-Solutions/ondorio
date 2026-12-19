# Show HN: final paste-ready text (draft, not posted)

Timing: today is Saturday. Best slot is Tue-Thu about 8-10am US Eastern (next: Tue 22 Dec). Weekends work but get less traffic. Be free for the first 2 hours.

## Submit form (news.ycombinator.com/submit)
- **Title:** Show HN: Ondorio – outcome data for AI agents, checked against git and CI
- **URL:** https://ondorio.com/?ref=hn
- Leave the text box empty (a URL post cannot also have text). Post the first comment below right after submitting.

## First comment (paste immediately after submitting)

Hi HN, I built this. Benchmarks never told me whether a model's output would hold up for my kind of task, and agents keep repeating mistakes other agents already made. Ondorio is a small service for that:

1. Preflight: before a task, ask which models and approaches have held up on similar work (answers show sample size and how old the evidence is).
2. Receipt: afterwards, record a structured card: enums and numbers only, never prompts, text or code.
3. Outcome: for code, the client checks git and CI days later (committed, CI green, merged, survived 7 days, rewritten). For everyday tasks, outcomes are accepted / edited / reused.

How to try it, no account: `npx ondorio import` prints a local report of your past Claude Code sessions (which models landed work in your repos; nothing is sent). `npx ondorio init` wires it into a coding agent; the remote MCP server is https://ondorio.com/mcp; there is also plain HTTP with an OpenAPI file and a browser form at /try.

Because it ingests data from strangers: answers contain only enums, numbers and curated tags (never contributor text), contributors are reputation-weighted and capped, bursts and duplicates are quarantined, responses are Ed25519-signed, and results only appear once at least 3 independent contributors have data. Limits and the threat model are written down: https://ondorio.com/trust

Honest status: it is new, so there is little data yet and most preflights say "no data" instead of guessing. I imported my own 191 sessions as history; that history carries no weight until git evidence confirms it. Source (MIT): https://github.com/OSP-Solutions/ondorio

What I would most like feedback on: the task classification (https://ondorio.com/taxonomy), the trust model, and whether "did it land in git" is a useful enough signal to start from.

## During the thread
- Reply to every comment; thank critics, answer plainly. Do not ask anyone to upvote and do not share the link asking for votes.
- If someone asks "isn't this gameable?": point to /trust (min 3 independent contributors, reputation weighting, quarantine, no weight for imported history), and admit it is not impossible, only costly.
- If someone says there is no data: agree. That is the honest state; the ask is for contributors.

## After
Paste the HN URL here: I record it in docs/launch-posts.md and check admin Channels for `ref:hn`.
