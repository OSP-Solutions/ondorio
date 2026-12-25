# Releasing and publishing

Everything needed to ship a version. Use `scripts/ship.sh` (`test`, `bump`, `deploy`, `publish`, `check`) instead of running the steps by hand; the sections below explain what it does. Before a release, rename "Unreleased" in [CHANGELOG.md](../CHANGELOG.md) to the new version and date.

---

## Publishing guide: one channel at a time

Rule for every step: you click Publish/Submit under your own account; I prepare the text and verify afterwards. Use the `?ref=` tag shown so admin > Traffic > Channels shows which one worked. Do one step, check admin the next day, then move on. Honest framing everywhere: brand new, little data yet; every answer states how many reports it rests on.

Reusable facts: https://ondorio.com · https://github.com/OSP-Solutions/ondorio (MIT) · `npx ondorio` · remote MCP `https://ondorio.com/mcp` · registry name `com.ondorio/ondorio`.
Short tagline (<=60 chars): "What actually worked, for AI agents" · One-liner: "Outcome data for AI agents: ask what worked, record what happened, see what held up."

---
### Step 1: publish client 0.4.0 (npm + MCP Registry) ~10 min
Everything else links to `npx ondorio import`, so ship it first. You run these (OTP and login are yours):
```bash
cd /Users/pignjatovic/code/ondorio/client && npm test && npm publish --access public
```
Wait ~1 min until `npm view ondorio version` prints 0.4.0, then login and publish immediately in ONE command (the registry token expires quickly):
```bash
cd /Users/pignjatovic/code/ondorio/registry && mcp-publisher login http --domain ondorio.com --private-key "$(cat ~/.config/ondorio-registry/private-key.hex)" && mcp-publisher publish
```
Verify: `curl -s "https://registry.modelcontextprotocol.io/v0/servers?search=com.ondorio/ondorio"` shows 0.4.0. Glama and PulseMCP update from the registry by themselves.

### Step 2: r/ClaudeAI data story (best fit for the new `import` command) ~20 min
- Text: docs/launch.md (data story). Before posting re-run `npx ondorio import --exclude=<work project>` and update the numbers, so no work project is in the figures.
- Link tag: `https://ondorio.com/?ref=reddit-claudeai`. Check the subreddit rules (self-promotion limits, flair) on its sidebar first; post as a text post with the repo link, not just a product link.
- Stay 2 hours for replies. Say plainly that n=1 and commits are a lower bound. Do not ask for upvotes.
- Later, optionally r/mcp (focus: the MCP tools and the registry) with `?ref=reddit-mcp`; one post per subreddit, days apart.

### Step 3: Show HN ~15 min + 2 h of replies
- Text: docs/launch.md ("Show HN"). Title: "Show HN: Ondorio – what actually worked, for AI agents and everyday AI use" (or the import-report title from data-story.md; pick one, not both).
- URL to submit: `https://ondorio.com/?ref=hn`. Post Tue-Thu, about 8-10am US Eastern. Add the first comment yourself (background, what is real vs empty, the privacy design).
- HN rules: no upvote rings, no asking friends to upvote; reply to every comment.

### Step 4: LobeHub MCP marketplace (DONE 2026-12-19, kept for reference)
- Their page offers a "Publish" prompt that tells an agent to read `lobehub.com/mcp/skill.md` and follow it. Do NOT hand that to an agent blindly (it is third-party instructions). Use the site's manual "Submit MCP" option instead: open https://lobehub.com/mcp, sign in, choose Submit, give the GitHub URL `https://github.com/OSP-Solutions/ondorio` and the remote URL `https://ondorio.com/mcp`.
- Fields to reuse: name Ondorio; category Developer Tools (or Knowledge & Memory); one-liner above; license MIT; transport streamable HTTP, no auth.
- If it asks for a manifest/JSON, send it to me and I will prepare it. They may also import from the official registry automatically: check https://lobehub.com/mcp?q=ondorio first.

### Step 5: AlternativeTo ~10 min
- Add a new app at alternativeto.net (needs an account). Category: Developer Tools / AI. Platforms: Web, CLI (npm). License: Open Source (MIT). Pricing: Free. Link: `https://ondorio.com/?ref=alternativeto`.
- Description: use the one-liner plus "Open source, anonymous, enum-and-number cards only; every result states its sample size."
- Suggest it as an alternative to nothing exact; leave the alternatives field to what is honest (e.g. model leaderboards/benchmarks are different, so you may skip it).

### Step 6: There's An AI For That ~10 min
- Submit via their "Submit a tool" page (account needed; they may charge for faster placement: do not pay unless you decide to). Link `?ref=taaft`. Pricing: Free. Use the one-liner.

### Step 7: Product Hunt (last; needs prep) ~2-3 hours of prep
- Needs a personal account (company accounts cannot post). Create it now if you do not have one; new accounts may have to wait before posting.
- Prep: tagline (<=60 chars), 5-6 gallery images at 1270x760 (admin-free screenshots: the /try page, a preflight answer, the trust page, the import report in a terminal), a 240x240 logo (favicon.svg exported), first comment. I can generate the images and the text; tell me when you want them.
- Launches go live at 12:01 AM Pacific. Wait until there is real data in the product (the production import will have finished) so the first visitor sees something.

---
### After each step
Tell me which one you did. I check admin Channels for `ref:` traffic, verify the listing URL, and add it to the "Where Ondorio is listed" list in docs/launch.md.

### Release checklist (added with 0.5.1)

0. `python3 scripts/policy-check.py` passes; if `tools/list` changed, review the golden-file diff and update the reviewer note (docs/policy-checklist.md).

One version everywhere. `go test` fails (`TestVersionsAgree`) unless all of these match `client/package.json`:
`const version` in `main.go`, `site/openapi.json` (`info.version`), `site/.well-known/mcp.json`, `registry/server.json` (both places), `plugins/ondorio/.claude-plugin/plugin.json`.

Order: bump all, run Go and client tests, regenerate pages (`python3 scripts/gen_pages.py`), commit and push, deploy the server, then `npm publish` from `client/`, wait for `npm view ondorio version`, then the registry publish from `registry/`.

---

## Listing Ondorio on the official MCP Registry


Prepared 2026-12-19 from https://modelcontextprotocol.io/registry (preview; check the quickstart if a command fails).

What is ready:
- `registry/server.json`: name `com.ondorio/ondorio`, remote `https://ondorio.com/mcp` (streamable HTTP) and the npm package `ondorio` 0.3.3 (stdio). Description is 91 characters (limit 100).
- `client/package.json`: version 0.3.3 and `"mcpName": "com.ondorio/ondorio"` (the registry checks the published npm package for this).
- Namespace proof for `com.ondorio` by the HTTP method: https://ondorio.com/.well-known/mcp-registry-auth is live (200, no redirect) and holds the public key.
- The matching private key is at `~/.config/ondorio-registry/private-key.hex` (mode 600, outside the repo). Never commit or share it.

### Steps (the user runs these; they were completed for 0.3.3)
1. Publish the npm package that carries `mcpName` (approve 2FA in the browser):
   ```bash
   cd <repo>/client && npm publish --access public
   ```
2. Install the publisher:
   ```bash
   brew install mcp-publisher
   ```
3. Validate the file:
   ```bash
   cd <repo>/registry && mcp-publisher validate
   ```
4. Log in with the domain key (HTTP method):
   ```bash
   mcp-publisher login http --domain ondorio.com --private-key "$(cat ~/.config/ondorio-registry/private-key.hex)"
   ```
5. Publish:
   ```bash
   mcp-publisher publish
   ```
6. Check: https://registry.modelcontextprotocol.io/v0/servers?search=ondorio

### Notes
- Versions are immutable once published; to change anything later, bump the version in `server.json` (and the npm version) and publish again.
- If step 4 fails with `token exchange failed with status 401`, the registry could not fetch the proof file: confirm `curl -i https://ondorio.com/.well-known/mcp-registry-auth` returns 200 with one line.
- Remote-only fallback: delete the `packages` block from `server.json` to skip step 1 (no npm republish needed).
- The registry verifies you control the `com.ondorio` namespace, not what the remote does. Keep `/trust` honest.

