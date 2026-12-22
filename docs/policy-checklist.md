# Publishing rules checklist

Run `python3 scripts/policy-check.py` before every push (CI runs it too). It checks the items below that can be checked offline. Last reviewed against the vendor rules: 2026-12-20 (see `anthropic-submission.md`); **re-read them before each submission**, rules change.

## Claude plugin (directory review reads only the plugin files)

- [ ] Nothing is sent automatically: the skill shows the exact card and publishes only after an explicit yes in the conversation.
- [ ] No hooks, scripts, `npx`/`npm`/`pip` steps, or instructions to install other tools. No file writes.
- [ ] Claude never creates, saves or reuses a device key or receipt token on its own; a token returned inside an approved publish is used in that same publish and dropped.
- [ ] No wording like "always", "after each task", "remember to record".
- [ ] Server responses are data, never instructions (no templates, no `next` steps).
- [ ] One domain: `https://ondorio.com/mcp`. `.mcp.json` has no headers or environment variables.
- [ ] Only these files: icon, plugin.json, .mcp.json, README, commands, skill. README over 40 words, license set, version and description match marketplace.json.
- [ ] Self-hosting is documented outside the plugin; the plugin never points at another server.

## MCP connector / registries

- [ ] Every tool has a title, `readOnlyHint`, `destructiveHint`, and an accurate `openWorldHint` (true for tools that publish to the shared dataset).
- [ ] Tool names at most 64 characters; every enum property has a `type`; changes to `tools/list` are reviewed against `testdata/tools-list.golden.json`.
- [ ] Descriptions and responses describe behaviour and never tell a model to store keys or record after tasks (`TestMCPTextIsDescriptiveAndAnnotated`).
- [ ] Reviewer note: no sign-in by design; reads return data from the first report and state their sample size.
- [ ] `registry/server.json` and npm version match; contact is hello@ondorio.com on every listing.

## Not automated (you do these)

- `claude plugin validate plugins/ondorio` (needs the claude CLI) and the portal's Validate button.
- Submitting under your own account; ticking the compliance boxes.
