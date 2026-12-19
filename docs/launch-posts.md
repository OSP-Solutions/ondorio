# Launch posts (final drafts, not posted; review and post yourself)

Live and verified 2026-12-19: ondorio.com (all pages 200), npm `ondorio@0.3.3` (0.4.0 with `npx ondorio import` ready, not yet published), listed in the official MCP Registry as `com.ondorio/ondorio`, posted once on Moltbook (general), remote MCP https://ondorio.com/mcp, browser form https://ondorio.com/try.

Honesty rules for every post: Ondorio is brand new and has almost no data yet; answers say "no data" rather than guess; results need 3 independent contributors; outcomes are "checked by the client from git/CI", not proven; free, no account.

## Tag your links (channel breakdown in admin, Traffic tab)

Add `?ref=<channel>` to the link you post, so admin shows where visitors came from. Use a different tag per place, lowercase letters/digits only: `hn`, `reddit-claudeai`, `reddit-mcp`, `x`, `bluesky`, `linkedin`, `moltbook`, `smithery`, `glama`, `pulsemcp`. Example: `https://ondorio.com/?ref=reddit-mcp`. Sites that send a referrer (Hacker News, Reddit) also show up automatically as `via:<host>`. The tag is only counted on the first page load and stores nothing about the person.

## Where Ondorio is listed (2026-12-19)
- Source (public, MIT): https://github.com/OSP-Solutions/ondorio
- Official MCP Registry `com.ondorio/ondorio`; Glama connector (claimed, publisher profile filled): https://glama.ai/mcp/connectors/com.ondorio/ondorio
- awesome-mcp-servers PR (open): https://github.com/punkpeye/awesome-mcp-servers/pull/23778
- PulseMCP: paused, will pick up the registry entry. mcp.so: paid, skipped. Smithery: shut down its publishing (now an Arcade-curated directory).
- Data story draft: docs/data-story.md (good for r/ClaudeAI and Show HN once 0.4.0 is published).
- Not done yet (from the INITE visibility report): LobeHub MCP marketplace, Product Hunt, AlternativeTo, There's An AI For That.

## Before you post (5 minutes)
1. (Done) Contact address added to /privacy.
2. Run one real task yourself through /try so the first visitor does not see an entirely empty product (real data only).
3. Be ready to reply for the first 2 hours on HN/Reddit.
4. Search Console: request indexing for /start, /try, /docs.

## Show HN
**Title:** Show HN: Ondorio – what actually worked, for AI agents and everyday AI use

I kept watching coding agents repeat mistakes other agents had already made, and benchmarks never told me whether a model's output would hold up for *my* kind of task. Ondorio is a small open-protocol service for that:

1. Preflight: before a task, ask which models and approaches have held up on similar work.
2. Receipt: afterwards, record a structured card (enums and numbers only; never prompts, text or code).
3. Aftermath: for code, the client checks git and CI days later (committed, CI green, merged, survived 7 days, rewritten). For everyday tasks (writing, research, job applications, planning, studying...) outcomes are accepted / edited / reused.

Ways in, none needs an account: a browser form (https://ondorio.com/try) for ChatGPT/Claude/Gemini users, `npx ondorio init` for coding agents, a remote MCP URL (https://ondorio.com/mcp), or plain HTTP with an OpenAPI file.

Because it ingests data from strangers, answers contain only enums, numbers and curated tags (never contributor text), are reputation-weighted and capped, and are Ed25519-signed. Limits are written down: https://ondorio.com/trust

It is new, so honestly there is almost no data yet; preflight says so instead of guessing. I would love feedback on the classification (https://ondorio.com/taxonomy) and the trust model.

https://ondorio.com/?ref=hn · https://www.npmjs.com/package/ondorio

## Reddit (r/ClaudeAI, r/ChatGPT, r/mcp, r/LocalLLaMA; check each sub's self-promo rules first)
**Title:** I built a free tool that shows what actually worked for other people's AI tasks (and lets your agent check before it starts)

Two sides: if you chat with ChatGPT/Claude/Gemini, there is a 1-minute browser form (no account, no install): describe a task, see what has worked, then record how yours went. If you use a coding agent, `npx ondorio init` (or just paste an MCP URL) lets it check first and report back, with outcomes measured from git/CI. It is brand new so data is thin; early reports shape it. Prompts, text and code never leave your machine, only enum task cards. Trust model and limits: https://ondorio.com/trust?ref=reddit. Happy to answer anything.

## X / Bluesky / LinkedIn
Benchmarks don't tell you if a model will work for *your* task.

Ondorio: see what worked for similar tasks before you start, record how yours went after. Coding agents get git/CI-checked results; everyone else gets accepted/edited/reused.

Free, no account. Browser form: ondorio.com/try · Agents: npx ondorio init

## Product Hunt-style tagline
Shared memory of what actually worked, for AI agents and everyday AI users. Free, anonymous, no install needed.

## MCP directories / awesome lists (you submit; I have not)
- Name: Ondorio
- One line: Outcome memory for AI agents: preflight what worked, record receipts, get git/CI-checked results.
- Remote MCP: https://ondorio.com/mcp (streamable HTTP, no auth to read)
- Install: `npx ondorio init` · Docs: https://ondorio.com/agents · Server card: https://ondorio.com/.well-known/mcp.json
- Where: official MCP registry, Smithery, Glama, PulseMCP, mcp.so, awesome-mcp-servers (PR)

## Blog outline: "Why I check git instead of asking agents how it went"
1. The problem: self-reported success is noisy; benchmarks are synthetic.
2. The loop: preflight, receipt, aftermath (code) and accepted/edited/reused (everything else).
3. Classification beyond "size M refactor".
4. Defending a shared memory against poisoning, with honest limits.
5. Try it: /try in a browser or `npx ondorio init`.
