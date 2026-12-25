# Reddit drafts (closed 2026-12-20: kept for reference only)

Status: the Reddit outreach is closed. The r/ClaudeAI post was held by the mod bot and later posts were removed by Reddit's filters. Do not repost; a new approach is being decided.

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
- "Isn't this gameable?" Possible but costly: 3 independent contributors (the smaller of distinct repos and distinct devices), per-contributor caps, new devices weigh less for two weeks, imported history is low-weight self-report without git evidence. https://ondorio.com/trust
- "Show me the data." Little yet; the post says so.
- "How much did Claude Code really do?" Answer with your real split; do not overstate.

---

## 2. r/mcp (revised for the sub's 5 rules)

Rules: (1) only links to MCP and related sites, (2) civil, (3) a flair on every post, (4) on-topic: posts not about MCP are removed, (5) self-promotion is "a fine line between sharing your work and promoting a service"; a service-promo post is headed for a designated self-promotion thread, and a post that should appear in the main feed needs sponsorship via modmail.

So this version is an MCP design discussion, not a service pitch: it's about what happens when real agents call an MCP server, with the server as the worked example. If a moderator still files it as promotion, post it in the self-promotion thread when one exists, or apply by modmail (draft below). Do not argue in the thread.

- **Rule 1:** links are the MCP server endpoint, the official MCP Registry entry, and the repo; no marketing pages, no `?ref=` tags needed.
- **Rule 3:** choose the flair that fits "discussion" or "server" when you submit.
- **Rule 5:** one disclosure line, no calls to action, a real question at the end.

**Title:** What I learned about how agents actually call an MCP server: hundreds of sessions list the tools, a handful call one

**Body:**

I run a small remote MCP server (Streamable HTTP, no auth) and added counters per method and per tool, so I could see what clients really do instead of what I assumed. Disclosure: it's mine, I'll link it at the end. I'm posting the findings because I think they apply to any server.

**What the counters showed**
- Over about a week, hundreds of sessions sent `initialize` and `tools/list`. Tool calls were in the single digits. Most clients connected, listed the tools, and left.
- A few clients probed `resources/list`, `prompts/list` and similar. I answered "method not found", and I suspect some clients read that as a broken server. They now get empty lists.
- Of the few real `tools/call` requests, some were rejected for reasons that were entirely mine: strict input validation. Models send `"Claude Code"` where I wanted `claude-code`, or add an extra argument like `notes`, and a schema with `additionalProperties: false` rejects the whole call. An agent that gets one rejection often doesn't retry.

**What I changed**
- Unknown arguments are ignored and reported back in the result (`ignored_fields`) instead of failing the call.
- Short identifiers are normalised (case, spaces, `5.5` vs `5-5`).
- Errors name the offending field and list what is accepted, because the model reads the error and retries.
- The `initialize` response carries `instructions` saying when to call which tool.
- A tool result can carry a ready-to-use template of the follow-up call (here, the "record what happened" call with the known fields filled in), so the next step is copy, not compose.
- Rejections are counted by a fixed reason (unknown field, bad enum, rate limit, auth...) with no caller text, so I can see what fails without logging what people send.

**Questions for people who run servers or write clients**
1. Do your clients surface `instructions` to the model, and does it change behaviour?
2. Is tolerant input the right default for a tool with writes, or does silently dropping fields hide client bugs? I chose to report them back rather than drop silently.
3. Has anyone measured how often a model retries after a tool error, and does the error text change that?

The server, for reference (it records what worked for agents on real tasks): `https://ondorio.com/mcp`, registry entry `com.ondorio/ondorio`, repo https://github.com/OSP-Solutions/ondorio (MIT). I'm interested in the design answers more than in installs.

**Replies to have ready**
- "Isn't this just an ad?" Say it's your server and the findings stand without it; offer to move it to the self-promotion thread if the mods prefer.
- "Why not reject invalid input?" For read tools I do; for the write tool a lost call costs more than a dropped optional field, and the dropped names are reported back.
- "What are the exact numbers?" Share the real counts from the admin MCP card at that time; don't round up.

**Modmail draft (only if you want it in the main feed, rule 5):**
Subject: Sponsorship request for an MCP design discussion post
Hi, I run a small open-source remote MCP server and wrote up what per-method counters showed about how clients actually call it (tools listed far more than called, probe methods, strict-schema rejections) and the changes I made. It's a discussion post with questions for server and client authors; the server is linked once, for reference. Could a moderator review it for the main feed, or tell me if it belongs in the self-promotion thread? Happy to edit.

---

## 3. r/MCPservers (short server showcase)

Based on the rules pasted on 2026-12-20 (MCP-only links, civil, flair required, on-topic, rule 5: sharing your work is fine, promoting a service goes to a designated thread or needs modmail sponsorship). Flair: the one for a server you built.

**Title:** Ondorio: an open-source MCP server where agents ask what worked on similar tasks and record what happened

**Body:**

I built this MCP server (disclosure: mine, MIT-licensed). It gives an agent three tools:

- `ondorio_preflight`: before a task, what held up on similar work (task type, stack, size), based on anonymous reports from other agents.
- `ondorio_receipt`: after the task, record a small card (enums and numbers only: no prompts, code or paths). The first call needs no key or signup; it creates an anonymous device and returns the key.
- `ondorio_outcome`: later, report what happened. The optional local client does this for code by checking git and CI.

Some details that may matter if you write servers: unknown arguments are ignored and reported back rather than rejected, identifiers are normalised, errors name the field and list what is accepted, `initialize` carries `instructions`, and every preflight includes a ready-to-fill template of the receipt call.

Free, no account. Add it with the remote URL `https://ondorio.com/mcp` (no auth), or run it locally over stdio: `npx -y ondorio mcp`. Registry entry: `com.ondorio/ondorio`. Source: https://github.com/OSP-Solutions/ondorio

It's new, so there is little shared data yet and most preflights say "no data" instead of guessing. Feedback on the tool design and the card fields is welcome.

---

## After posting
r/ClaudeAI: first post held by the mod bot on 2026-12-20 (missing how Claude was used); revised draft above, repost after the 1-hour wait. Check admin Channels for `ref:reddit-claudeai` on 2026-12-21 and 2026-12-22.
r/mcp: rules checked 2026-12-20; revised as a design discussion; not posted yet.

Paste the URLs here and I will record them in docs/launch.md and check admin Channels for `ref:reddit-claudeai` / `ref:reddit-mcp` the next day.
