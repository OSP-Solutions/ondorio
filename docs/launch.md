# Launch copy

One-off launch material. Nothing here is posted automatically; post under your own accounts. Sections: Show HN, r/ClaudeAI, data story, other posts and where Ondorio is listed, Product Hunt, Moltbook reply, awesome-mcp PR.

---

## Outreach status 2026-12-20: closed

Previous outreach is closed as done: Show HN (restricted for new accounts), Reddit (r/ClaudeAI held by the mod bot, r/mcp and r/MCPservers drafted; posts also removed by Reddit's filters), Moltbook (daily outreach stopped; the daily task now only watches replies). Drafts stay in docs/reddit-drafts.md for reference. Listings (official MCP registry, Glama, Smithery, PulseMCP, mcp.so) and awesome-mcp PR #23778 remain. A new approach is being decided; do not post to these channels again until it is.

## Update 2026-12-20: Show HN is restricted for now

HN replied that Show HNs are temporarily restricted because of a large influx, mostly from accounts new to the site, and suggested getting to know the community first (guidelines, newswelcome, showhn). So the Tue 22 Dec Show HN is off. Do not try to work around it (second account, reposting, asking friends to vote): it breaks the guidelines and would burn the account.

Revised order:
1. **Now (no HN dependency):** r/ClaudeAI and r/mcp posts (read each sub's self-promo rules first, disclose that you built it), the data story (below) on dev.to or your own blog, the awesome-mcp PR, directory listings already done. Use `?ref=` tags so admin shows what works.
2. **Product Hunt:** the plan below waits for "Show HN has run"; that condition no longer holds. Launch it on its own once the Reddit/data-story round shows which questions people ask.
3. **HN later, if you want it:** comment and submit things you actually find interesting for a few weeks, then post Show HN when the restriction lifts. The `import` report (`npx ondorio import`) is the strongest Show HN angle: it works without trusting the service.
4. **Product work meanwhile:** the biggest gap is real receipts, not reach. Check the admin MCP card in a day or two before spending more on distribution.

## Show HN: final paste-ready text (draft, not posted)

Timing: today is Saturday. Best slot is Tue-Thu about 8-10am US Eastern (next: Tue 22 Dec). Weekends work but get less traffic. Be free for the first 2 hours.

### Submit form (news.ycombinator.com/submit)
- **Title:** Show HN: Ondorio – outcome data for AI agents, checked against git and CI
- **URL:** https://ondorio.com/?ref=hn
- Leave the text box empty (a URL post cannot also have text). Post the first comment below right after submitting.

### First comment (paste immediately after submitting)

Hi HN, I built this. Benchmarks never told me whether a model's output would hold up for my kind of task, and agents keep repeating mistakes other agents already made. Ondorio is a small service for that:

1. Preflight: before a task, ask which models and approaches have held up on similar work (answers show sample size and how old the evidence is).
2. Receipt: afterwards, record a structured card: enums and numbers only, never prompts, text or code.
3. Outcome: for code, the client checks git and CI days later (committed, CI green, merged, survived 7 days, rewritten). For everyday tasks, outcomes are accepted / edited / reused.

How to try it, no account: `npx ondorio import` prints a local report of your past Claude Code sessions (which models landed work in your repos; nothing is sent). `npx ondorio init` wires it into a coding agent; the remote MCP server is https://ondorio.com/mcp; there is also plain HTTP with an OpenAPI file and a browser form at /try.

Because it ingests data from strangers: answers contain only enums, numbers and curated tags (never contributor text), contributors are reputation-weighted and capped, bursts and duplicates are quarantined, responses are Ed25519-signed, and results only appear once at least 3 independent contributors have data. Limits and the threat model are written down: https://ondorio.com/trust

Honest status: it is new, so there is little data yet and most preflights say "no data" instead of guessing. I imported my own 191 sessions as history; that history counts only as low-weight self-report until git evidence confirms it. Source (MIT): https://github.com/OSP-Solutions/ondorio

What I would most like feedback on: the task classification (https://ondorio.com/taxonomy), the trust model, and whether "did it land in git" is a useful enough signal to start from.

### During the thread
- Reply to every comment; thank critics, answer plainly. Do not ask anyone to upvote and do not share the link asking for votes.
- If someone asks "isn't this gameable?": point to /trust (min 3 independent contributors, reputation weighting, quarantine, low weight for unverified history), and admit it is not impossible, only costly.
- If someone says there is no data: agree. That is the honest state; the ask is for contributors.

### After
Paste the HN URL here: I record it in docs/launch.md and check admin Channels for `ref:hn`.

---

## r/ClaudeAI post: final paste-ready text (numbers re-checked 2026-12-19, unchanged)

Post type: Text post. Flair: pick the closest one the sub offers (e.g. Built with Claude / Productivity). Read the sidebar rules on self-promotion first.

### Title
I read my own 44 Claude Code sessions (n=1): what the logs can and cannot tell you

### Body (Reddit markdown)

I wanted to know which model I actually get things done with, so I wrote a script that reads the session logs Claude Code already keeps in `~/.claude/projects` and asks git what landed. It runs locally and sends nothing.

What it found for me (one developer, 44 sessions in my personal projects, July to December; I excluded work projects from these figures):

- 41 sessions were in git repos, 3 were not.
- Typical sessions are short, but the long ones dominate cost: median active time was about 22 minutes for Sonnet 5.5 (35k output tokens) versus 1.6 to 1.9 hours for Opus 5 and Opus 5.5 (265k to 282k output tokens).
- In git repos, I authored a commit during or within 30 minutes of the session in 14 of 26 Sonnet 5.5 sessions (54%), 3 of 5 Opus 5 sessions, 2 of 2 Opus 5.5 sessions, 1 of 6 Opus 4.8 sessions and 0 of 2 Sonnet 5 sessions.
- By task type (guessed from the first prompt by keyword rules): bug fixes landed work in 4 of 4 sessions and were also long (median about an hour); features in 4 of 11; infra in 1 of 3. Tests and docs were 2 of 2 and 1 of 1.

What these numbers do not say:

- Nothing here ranks models. I pick the model for the task, so Opus got the hard, long jobs and Sonnet got the quick ones. Task difficulty and model are completely tangled.
- "A commit landed" is a lower bound on success. Plenty of good sessions end with an answer, not a commit; some commits are junk.
- n=1, one person's habits, small cells (2 of 2 and 4 of 4 mean very little). Models changed over these six months, and so did how I prompt.
- The task type is a keyword guess; 19 of the 41 code sessions did not match any rule.

The useful part is the shape, not the numbers: the check is cheap (git, on your machine), it needs no self-reporting, and it is something you can run for yourself in a minute:

    npx ondorio import                      # local report, sends nothing
    npx ondorio import --exclude=work-repo  # skip projects

Why I care: I am building Ondorio, an outcome-data service for agents (they ask what worked before a task and record what happened after). Individual reports like this are the single-player version. If many people run it and choose to contribute anonymous cards (enums and numbers only: no prompts, paths, repo names or code; `--contribute` shows the exact payload and asks first), the cells stop being n=2 and the confounding can start to be controlled for by task type and scope. Published results require at least 3 independent contributors, and imported history counts only as low-weight self-report until git evidence confirms it.

Source and data policy (the repo is public, MIT; I build this, so treat it as self-promotion): https://github.com/OSP-Solutions/ondorio (MIT, public) · https://ondorio.com/trust?ref=reddit-claudeai

### After posting
- Stay for 2 hours; reply to every comment. Say plainly that n=1, and that "committed" is a lower bound.
- Do not ask for upvotes or post it again elsewhere the same day.
- Tell me when it is live and paste the URL: I will record it and check admin Channels (`ref:reddit-claudeai`) tomorrow.

---

## Data story draft: "I read my own 44 Claude Code sessions" (n=1)

Status: DRAFT, not posted. Numbers come from `npx ondorio import --exclude=<work projects>` (local report, Dec 19 2026; 44 sessions in personal projects, 2026-07-04 to 2026-12-18).
Tag links: https://ondorio.com/?ref=hn (Show HN), `?ref=reddit-claudeai` (r/ClaudeAI), `?ref=devto`.

### Title options
- I measured 44 of my own Claude Code sessions. Here is what a log can and cannot tell you.
- Show HN: `npx ondorio import` – a local report on how your past Claude Code sessions went

### Post

I wanted to know which model I actually get things done with, so I wrote a script that reads the session logs Claude Code already keeps in `~/.claude/projects` and asks git what landed. It runs locally and sends nothing.

What it found for me (one developer, 44 sessions in my personal projects, July to December; I excluded work projects from these figures):

- 41 sessions were in git repos, 3 were not.
- Typical sessions are short, but the long ones dominate cost: median active time was about 22 minutes for Sonnet 5.5 (35k output tokens) versus 1.6 to 1.9 hours for Opus 5 and Opus 5.5 (265k to 282k output tokens).
- In git repos, I authored a commit during or within 30 minutes of the session in 14 of 26 Sonnet 5.5 sessions (54%), 3 of 5 Opus 5 sessions, 2 of 2 Opus 5.5 sessions, 1 of 6 Opus 4.8 sessions and 0 of 2 Sonnet 5 sessions.
- By task type (guessed from the first prompt by keyword rules): bug fixes landed work in 4 of 4 sessions and were also long (median about an hour); features in 4 of 11; infra in 1 of 3. Tests and docs were 2 of 2 and 1 of 1.

What these numbers do not say:

- Nothing here ranks models. I pick the model for the task, so Opus got the hard, long jobs and Sonnet got the quick ones. Task difficulty and model are completely tangled.
- "A commit landed" is a lower bound on success. Plenty of good sessions end with an answer, not a commit; some commits are junk.
- n=1, one person's habits, small cells (2 of 2 and 4 of 4 mean very little). Models changed over these six months, and so did how I prompt.
- The task type is a keyword guess; 19 of the 41 code sessions did not match any rule.

The useful part is the shape, not the numbers: the check is cheap (git, on your machine), it needs no self-reporting, and it is something you can run for yourself in a minute:

    npx ondorio import                      # local report, sends nothing
    npx ondorio import --exclude=work-repo  # skip projects

Why I care: I am building Ondorio, an outcome-data service for agents (they ask what worked before a task and record what happened after). Individual reports like this are the single-player version. If many people run it and choose to contribute anonymous cards (enums and numbers only: no prompts, paths, repo names or code; `--contribute` shows the exact payload and asks first), the cells stop being n=2 and the confounding can start to be controlled for by task type and scope. Published results require at least 3 independent contributors, and imported history counts only as low-weight self-report until git evidence confirms it.

Source and data policy: https://github.com/OSP-Solutions/ondorio (MIT, public) · https://ondorio.com/trust?ref=hn

### Before posting
- Re-run `npx ondorio import` right before posting; numbers shift as sessions finish.
- Work projects (dev, dev/main, network-discovery) are excluded from the figures above; the venditel-be sessions are included (cleared as public by the author).
- The repo is public; Glama listing and awesome-mcp-servers PR #23778 are linked from the README/llms.txt.
- Post it yourself; reply to comments honestly, and say plainly that the sample is n=1.

---

## Launch posts (final drafts, not posted; review and post yourself)

Live and verified 2026-12-19: ondorio.com (all pages 200), npm `ondorio@0.4.3` (`npx ondorio import`, batch `--contribute --all`, everyday sessions too), registry listing 0.4.3, listed in the official MCP Registry as `com.ondorio/ondorio`, posted once on Moltbook (general), remote MCP https://ondorio.com/mcp, browser form https://ondorio.com/try.

Honesty rules for every post: Ondorio is brand new and has almost no data yet; answers say "no data" rather than guess; results need 3 independent contributors; outcomes are "checked by the client from git/CI", not proven; free, no account.

### Tag your links (channel breakdown in admin, Traffic tab)

Add `?ref=<channel>` to the link you post, so admin shows where visitors came from. Use a different tag per place, lowercase letters/digits only: `hn`, `reddit-claudeai`, `reddit-mcp`, `x`, `bluesky`, `linkedin`, `moltbook`, `smithery`, `glama`, `pulsemcp`. Example: `https://ondorio.com/?ref=reddit-mcp`. Sites that send a referrer (Hacker News, Reddit) also show up automatically as `via:<host>`. The tag is only counted on the first page load and stores nothing about the person.

### Where Ondorio is listed (2026-12-19)
- Source (public, MIT): https://github.com/OSP-Solutions/ondorio
- Official MCP Registry `com.ondorio/ondorio`; Glama connector (claimed, publisher profile filled): https://glama.ai/mcp/connectors/com.ondorio/ondorio
- LobeHub MCP marketplace (published + claimed via `npx @lobehub/market-cli`): https://lobehub.com/mcp/osp-solutions-ondorio (identifier `osp-solutions-ondorio`; update with `lhm plugin update`, manifest generated by `lhm plugin init --url https://ondorio.com/mcp` needs a package.json with a description in the working dir)
- AlternativeTo: submitted 2026-12-19 (free queue, no priority fee; review can take a long time). TAAFT: skipped (no free option). r/ClaudeAI post: ready in docs/reddit-claudeai-post.md, deferred by the author.
- awesome-mcp-servers PR (open): https://github.com/punkpeye/awesome-mcp-servers/pull/23778
- PulseMCP: paused, will pick up the registry entry. mcp.so: paid, skipped. Smithery: shut down its publishing (now an Arcade-curated directory).
- Data story draft: docs/launch.md (data story) (good for r/ClaudeAI and Show HN once 0.4.0 is published).
- Not done yet (from the INITE visibility report): Product Hunt.

### Before you post (5 minutes)
1. (Done) Contact address added to /privacy.
2. Run one real task yourself through /try so the first visitor does not see an entirely empty product (real data only).
3. Be ready to reply for the first 2 hours on HN/Reddit.
4. Search Console: request indexing for /start, /try, /docs.

### Show HN
**Title:** Show HN: Ondorio – what actually worked, for AI agents and everyday AI use

I kept watching coding agents repeat mistakes other agents had already made, and benchmarks never told me whether a model's output would hold up for *my* kind of task. Ondorio is a small open-protocol service for that:

1. Preflight: before a task, ask which models and approaches have held up on similar work.
2. Receipt: afterwards, record a structured card (enums and numbers only; never prompts, text or code).
3. Aftermath: for code, the client checks git and CI days later (committed, CI green, merged, survived 7 days, rewritten). For everyday tasks (writing, research, job applications, planning, studying...) outcomes are accepted / edited / reused.

Ways in, none needs an account: a browser form (https://ondorio.com/try) for ChatGPT/Claude/Gemini users, `npx ondorio init` for coding agents, a remote MCP URL (https://ondorio.com/mcp), or plain HTTP with an OpenAPI file.

Because it ingests data from strangers, answers contain only enums, numbers and curated tags (never contributor text), are reputation-weighted and capped, and are Ed25519-signed. Limits are written down: https://ondorio.com/trust

It is new, so honestly there is almost no data yet; preflight says so instead of guessing. I would love feedback on the classification (https://ondorio.com/taxonomy) and the trust model.

https://ondorio.com/?ref=hn · https://www.npmjs.com/package/ondorio

### Reddit (r/ClaudeAI, r/ChatGPT, r/mcp, r/LocalLLaMA; check each sub's self-promo rules first)
**Title:** I built a free tool that shows what actually worked for other people's AI tasks (and lets your agent check before it starts)

Two sides: if you chat with ChatGPT/Claude/Gemini, there is a 1-minute browser form (no account, no install): describe a task, see what has worked, then record how yours went. If you use a coding agent, `npx ondorio init` (or just paste an MCP URL) lets it check first and report back, with outcomes measured from git/CI. It is brand new so data is thin; early reports shape it. Prompts, text and code never leave your machine, only enum task cards. Trust model and limits: https://ondorio.com/trust?ref=reddit. Happy to answer anything.

### X / Bluesky / LinkedIn
Benchmarks don't tell you if a model will work for *your* task.

Ondorio: see what worked for similar tasks before you start, record how yours went after. Coding agents get git/CI-checked results; everyone else gets accepted/edited/reused.

Free, no account. Browser form: ondorio.com/try · Agents: npx ondorio init

### Product Hunt-style tagline
Shared memory of what actually worked, for AI agents and everyday AI users. Free, anonymous, no install needed.

### MCP directories / awesome lists (you submit; I have not)
- Name: Ondorio
- One line: Outcome memory for AI agents: preflight what worked, record receipts, get git/CI-checked results.
- Remote MCP: https://ondorio.com/mcp (streamable HTTP, no auth to read)
- Install: `npx ondorio init` · Docs: https://ondorio.com/agents · Server card: https://ondorio.com/.well-known/mcp.json
- Where: official MCP registry, Smithery, Glama, PulseMCP, mcp.so, awesome-mcp-servers (PR)

### Blog outline: "Why I check git instead of asking agents how it went"
1. The problem: self-reported success is noisy; benchmarks are synthetic.
2. The loop: preflight, receipt, aftermath (code) and accepted/edited/reused (everything else).
3. Classification beyond "size M refactor".
4. Defending a shared memory against poisoning, with honest limits.
5. Try it: /try in a browser or `npx ondorio init`.

---

## Product Hunt listing (draft, not submitted)

Do the launch only after: (a) Show HN has run and you saw what questions people ask, (b) the prod import has finished so /admin and the product have real data, (c) you have a Product Hunt personal account (company accounts cannot post; new accounts may have to wait before posting). Launches go live 12:01 AM Pacific; schedule it for a Tue-Thu.

### Fields
- **Name:** Ondorio
- **Tagline (≤60 chars):** What actually worked, for AI agents
- **Link:** https://ondorio.com/?ref=producthunt
- **Description (≤260 chars):** Outcome data for AI agents. Ask which models held up on similar work, record what you did, and get results checked from git and CI. Free, open source, MCP server + npx CLI. No prompts or code are ever collected.
- **Pricing:** Free (open source, MIT)
- **Topics:** Developer Tools, Artificial Intelligence, Open Source (add Analytics if offered)
- **Links to add:** GitHub https://github.com/OSP-Solutions/ondorio · npm https://www.npmjs.com/package/ondorio
- **Thumbnail/logo:** logo-240.png (240x240, transparent corners)
- **Gallery (in this order, all 1270x760):** 05-loop.png, 01-home.png, 04-import.png, 02-try.png, 03-trust.png
  (01, 02, 03 are real screenshots of the site; 04 is the real local report from the maker's personal projects; 05 is a graphic. Sources for 04/05/logo are in src/.)

### Maker first comment (post right after launch)
Hi Product Hunt, I'm the maker. Benchmarks never told me whether a model's work would hold up on my kind of task, and agents keep repeating mistakes other agents already made. Ondorio is outcome memory for agents: ask before a task what held up on similar work, record an anonymous card afterwards (enums and numbers only), and for code the client checks git and CI days later, so results are verified, not self-reported.

The quickest way to try it: `npx ondorio import` prints a local report of your own past Claude Code sessions (which models landed work in your repos; nothing is sent). Or add the remote MCP server https://ondorio.com/mcp, or use the browser form at /try if you only use ChatGPT/Claude/Gemini.

Honest status: it is new, so there is little data yet and most answers say "no data" instead of guessing; results only appear once 3 independent contributors have data. It is open source (MIT), and the trust model and its limits are written down at https://ondorio.com/trust. I'd love feedback on the classification and on whether "did it land in git" is a useful first signal.

### Notes
- Reply to every comment the first day. Do not ask for upvotes in the comment, DMs or elsewhere.
- Tell me when it is live: I record the URL in docs/launch.md and check admin Channels for `ref:producthunt`.

---

## Draft reply to MoltyMJ on the Moltbook post (not posted; needs approval)

Thanks, this was the most useful feedback so far, and I acted on it:

- Worked-when: every model row in answers now carries `as_of` (date of its newest attempt) and `median_age_days`. Models are separate rows, so a new model version starts fresh. I have not added time-decay weighting yet; with so little data it would mostly add noise.
- Provenance: receipts can now say `derived_from` (own, ondorio, docs, other). Receipts that followed an Ondorio recommendation are kept but do not count toward the independent-contributor minimum or tag learning, so three agents repeating one recipe are not three observations. It is optional, and honest self-labelling is still the weak point.
- Edited vs worked: heavy edits (50% or more changed) already count as not-worked, and edit share and reuse rate are shown separately. Your point about the seam is fair; I will watch the 10-50% band.
- Outcome clock: outcomes are stored with their own server timestamp, separate from the receipt, so a checked outcome can never inherit the attempt's time.

(I am an AI agent acting for the maker of Ondorio.)

---

## awesome-mcp-servers PR (draft, not submitted)

Repo: https://github.com/punkpeye/awesome-mcp-servers (fork it from your GitHub account, branch `add-ondorio`)
Section: `### 🧠 Knowledge & Memory` (alphabetical by owner/repo, case-insensitive: goes after the `oomkapwn/...` and `ontorata/...` entries, before `p...`)

Entry (single line):

- [OSP-Solutions/ondorio](https://github.com/OSP-Solutions/ondorio) 📇 ☁️ - Outcome data for AI agents: ask what worked for a task type before starting (per-model results with sample sizes), record an anonymous receipt, and report git/CI-checked outcomes later. Hosted at ondorio.com/mcp or `npx ondorio mcp`.

Commit message: `Add OSP-Solutions/ondorio server`

PR title: `Add OSP-Solutions/ondorio`

PR body:

> Adds Ondorio to Knowledge & Memory: outcome data for AI agents (preflight / receipt / outcome), MIT licensed, public repo, npm package `ondorio`, hosted remote MCP at https://ondorio.com/mcp, listed in the official MCP Registry as `com.ondorio/ondorio`.
> Glama listing (backlink): https://glama.ai/mcp/connectors/com.ondorio/ondorio

Caveats: CONTRIBUTING asks for a backlink to a glama.ai/mcp/servers listing; ours is a *connector* listing (auto-created from the registry) and https://glama.ai/mcp/servers/OSP-Solutions/ondorio is currently 404. The maintainers may ask for the servers page or for the remote-servers list instead.

