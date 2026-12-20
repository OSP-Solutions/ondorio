# Reddit drafts (not posted)

Post under your own account. Read each sub's rules and sidebar on self-promotion first, say in the post that you built the thing, do not ask for upvotes, do not cross-post the same day, and stay for the first two hours to reply. Tag links so admin shows what worked: `?ref=reddit-claudeai`, `?ref=reddit-mcp`.

Numbers in `[brackets]` are yours to fill: run `npx ondorio import --exclude=<work-folder>` on your machine and copy the figures from the report. The older figures in docs/launch.md (44 sessions) are stale; the importer now also checks whether work is still on your main line a week later, which is the better number to quote.

---

## 1. r/ClaudeAI (ask for users and contributors)

**I could not read r/ClaudeAI's current rules** (my fetch tool is blocked from reddit.com), so this draft follows the conditions subs usually set for self-promotion and you must check it against the live rules first: open the sidebar and "Rules" on the sub, look for a self-promotion / "built with Claude" / project-showcase rule, a weekly or megathread for projects, a required flair, any limit on links or on posting your own tool more than once, and a minimum account age or karma. If the sub wants project posts in a megathread, post it there instead (same text, shorter). If you paste the rules here I will adjust the draft line by line.

How it follows the usual conditions: it says up front that you built it, it is free with no signup, it gives something usable in one minute that stands on its own, it asks for feedback and participation rather than votes, it has one product link plus the repo, and it states what the tool does not do yet.

**Flair:** the one for projects you built with or for Claude, if the sub has it.

**Title:** I built a free tool that shows what actually worked for other people's Claude Code tasks, and I'm looking for people to try it and contribute

**Body:**

I'm the developer of Ondorio, a free, open-source (MIT) service I built because I could not tell, for my own kind of work, which model or approach would hold up. Benchmarks use made-up tasks; I wanted outcomes from real ones.

What it does, for Claude Code users:

1. **Before a task**, your agent can ask what has held up on similar work (task type, stack, size).
2. **Afterwards**, it records a small anonymous card: enums and numbers only. No prompts, no code, no file or repo names.
3. **Days later**, the local client checks git: was it committed, is it still on your main branch a week on, was it rewritten. So results are checked against what happened, not only self-reported.

I'm asking for two things, whichever you are up for:

- **Try it (1 minute, nothing is sent):** `npx ondorio import` reads the Claude Code logs you already have and prints a local report of which models landed work in your repos. It sends nothing. Skip projects with `--exclude=<folder>`.
- **Contribute if you can:** add `--contribute` and it shows the exact anonymous cards first and asks before sending anything. Or run `npx ondorio init --hooks` in a project so future sessions report automatically. Everyone can see what happened to their own data with `npx ondorio me`, including which receipts count and why not.

Honest state: it is new and there is almost no shared data yet, so most questions get "no data" instead of a guess. A result is only published when at least 3 independent contributors report on one model, and imported history carries no weight until git evidence confirms it. That is exactly why I'm asking: the numbers only become useful with more people.

What I'd most like feedback on: is anything in the card too revealing for you to be comfortable sending, what would make you actually run it, and is the classification of task types sensible (https://ondorio.com/taxonomy)?

Repo (MIT): https://github.com/OSP-Solutions/ondorio · how trust works and its limits: https://ondorio.com/trust?ref=reddit-claudeai

**Replies to have ready**
- "What exactly is sent?" The card shown by `--contribute` before anything leaves: task type, model, size buckets, rounded date, a salted hash of the git remote, and git-checked outcomes. Never prompts, paths, repo names, commit messages or code. https://ondorio.com/privacy
- "Isn't this gameable?" Possible, but costly: 3 independent contributors minimum (the smaller of distinct repos and distinct devices), per-contributor caps, new devices weigh less for two weeks, imported history has no weight without git evidence. https://ondorio.com/trust
- "Show me the data." There is little yet; https://ondorio.com/state shows exact counts and how close each task type is to a result.
- "Why npm / Node?" The client is zero-dependency Node; there is also a remote MCP URL and plain HTTP.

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
