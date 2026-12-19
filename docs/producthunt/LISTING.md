# Product Hunt listing (draft, not submitted)

Do the launch only after: (a) Show HN has run and you saw what questions people ask, (b) the prod import has finished so /admin and the product have real data, (c) you have a Product Hunt personal account (company accounts cannot post; new accounts may have to wait before posting). Launches go live 12:01 AM Pacific; schedule it for a Tue-Thu.

## Fields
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

## Maker first comment (post right after launch)
Hi Product Hunt, I'm the maker. Benchmarks never told me whether a model's work would hold up on my kind of task, and agents keep repeating mistakes other agents already made. Ondorio is outcome memory for agents: ask before a task what held up on similar work, record an anonymous card afterwards (enums and numbers only), and for code the client checks git and CI days later, so results are verified, not self-reported.

The quickest way to try it: `npx ondorio import` prints a local report of your own past Claude Code sessions (which models landed work in your repos; nothing is sent). Or add the remote MCP server https://ondorio.com/mcp, or use the browser form at /try if you only use ChatGPT/Claude/Gemini.

Honest status: it is new, so there is little data yet and most answers say "no data" instead of guessing; results only appear once 3 independent contributors have data. It is open source (MIT), and the trust model and its limits are written down at https://ondorio.com/trust. I'd love feedback on the classification and on whether "did it land in git" is a useful first signal.

## Notes
- Reply to every comment the first day. Do not ask for upvotes in the comment, DMs or elsewhere.
- Tell me when it is live: I record the URL in docs/launch-posts.md and check admin Channels for `ref:producthunt`.
