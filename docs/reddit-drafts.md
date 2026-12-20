# Reddit drafts (not posted)

Post under your own account. Read each sub's rules and sidebar on self-promotion first, say in the post that you built the thing, do not ask for upvotes, do not cross-post the same day, and stay for the first two hours to reply. Tag links so admin shows what worked: `?ref=reddit-claudeai`, `?ref=reddit-mcp`.

Numbers in `[brackets]` are yours to fill: run `npx ondorio import --exclude=<work-folder>` on your machine and copy the figures from the report. The older figures in docs/launch.md (44 sessions) are stale; the importer now also checks whether work is still on your main line a week later, which is the better number to quote.

---

## 1. r/ClaudeAI (Showcase, revised after the mod bot's removal)

**What happened:** the first version was held by the mod bot under the updated rule 7 (announcement: https://www.reddit.com/r/ClaudeAI/comments/1qe5wtt/rule_7_is_getting_a_glowup_less_spam_more_how_the/). Its decision: the method was useful but the post was mainly a tool promo, and it lacked **how Claude was used to build the project**. The checklist it applies, and where this version meets each item:

| Requirement | Where |
|---|---|
| Says you built it | first line |
| Says it was built with Claude Code (or for Claude) | first line + "How I built it" |
| Clear description of what was built, how Claude Code helped, and what the product does | the three sections |
| Says it is free to try and shows how | "Try it" |
| Minimal marketing language | plain wording, no superlatives, limits stated |
| No affiliate or referral links (a project link is fine) | one repo link, one site link; the `?ref=` tag is a plain analytics tag, remove it if you prefer |
| No job-seeking or resume content | none |

Repost only after the hour the bot asks you to wait. Fill in the two `[bracketed]` facts about how you worked with Claude Code: only you know them, and the mods want specifics, so keep them true.

**Flair:** the Showcase / project flair.

**Title:** I built Ondorio with Claude Code: a free tool that checks whether Claude Code's work was still there a week later

**Body:**

I built Ondorio with Claude Code, and it is free to try. It's a small open-source (MIT) tool that reads the Claude Code session logs you already have, asks git what happened to the work afterwards, and prints a local report. Below: what it does, how Claude Code built it, and how to try it.

**What it does**
- `npx ondorio import` reads `~/.claude/projects` on your machine and, for each session, asks git whether a commit landed, whether it is still on your main branch a week later and not reverted, and (for work two weeks old) how much of the lines it added `git blame` still attributes to it. It prints a report by model and task type. It sends nothing.
- Optionally, `--contribute` previews anonymous cards (enums and numbers: task type, model, size buckets, git-checked outcome; no prompts, code, paths or repo names) and asks before sending. The service combines many people's cards, so results can be split by task type, which one person's history cannot. A result is only published once 3 independent contributors report on one model.
- Agents can also ask it before a task what has held up on similar work, over MCP or plain HTTP.

**How I built it with Claude Code**
- Claude Code wrote nearly all of the code: a Go server with SQLite (one static binary), a zero-dependency Node client, the importer, the MCP server and the website generator. [Add: how you worked, e.g. you wrote the product decisions and acceptance criteria, Claude Code implemented, and you reviewed diffs and ran the publishing yourself.]
- It ran the tests in Docker after each change (Go tests plus the client's tests), which kept the many changes safe. The importer's git checks are tested against throwaway repos with backdated commits that Claude Code generated.
- It analysed the production database for me and found real problems from it: a sitemap listing pages that returned 404, an MCP server that agents called but never posted to because strict input validation rejected capitalised model names and stray fields, and a measurement that overstated "rewritten" in busy files. Each became a fix with a test.
- [Add one thing that went wrong or surprised you, e.g. where Claude Code needed correcting; the mods ask for how it helped, and honest limits make it more useful.]
- The tool is also used on its own repo: Claude Code's sessions on this project post anonymous receipts to it.

**Try it (free, no account, nothing leaves your machine by default)**

    npx ondorio import                      # local report only
    npx ondorio import --exclude=work-repo  # leave projects out

To help, and only if you're comfortable: `--contribute` (shows the exact cards first), or `npx ondorio init --hooks` in a project so later sessions report automatically. `npx ondorio me` shows what happened to your own data. It's new and there is almost no shared data yet, so most questions get "no data" rather than a guess: https://ondorio.com/state shows the real counts. I'd appreciate feedback on anything in the card you wouldn't send, and on the task types (https://ondorio.com/taxonomy).

Repo (MIT): https://github.com/OSP-Solutions/ondorio · site and trust model: https://ondorio.com/trust?ref=reddit-claudeai

**Replies to have ready**
- "What exactly is sent?" Only the card `--contribute` previews, after you say yes. https://ondorio.com/privacy
- "Isn't this gameable?" Possible but costly: 3 independent contributors (the smaller of distinct repos and distinct devices), per-contributor caps, new devices weigh less for two weeks, imported history has no weight without git evidence. https://ondorio.com/trust
- "Show me the data." Little yet; the post says so.
- "How much did Claude Code really do?" Answer with your real split; do not overstate.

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
r/ClaudeAI: first post held by the mod bot on 2026-12-20 (missing how Claude was used); revised draft above, repost after the 1-hour wait. Check admin Channels for `ref:reddit-claudeai` on 2026-12-21 and 2026-12-22.
r/mcp: not posted yet.

Paste the URLs here and I will record them in docs/launch.md and check admin Channels for `ref:reddit-claudeai` / `ref:reddit-mcp` the next day.
