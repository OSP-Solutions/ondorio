# ChatGPT directory submission (OpenAI) — prep, 2026-12-20

Sources (OpenAI, fetched 2026-12-20): developers.openai.com/plugins/deploy/submission, /plugins/deploy/app-review, /apps-sdk/app-developer-guidelines. Pages now say "plugin"; they may change. Portal: https://platform.openai.com/plugins ("Upload new or existing plugin"). Nothing here has been submitted.

## What only you can do
1. Identity verification (individual or business) at https://platform.openai.com/settings/organization/general. Publishing under an unverified name is rejected. Use a global-residency project (EU residency can't submit MCP plugins).
2. Role: org owner, or a member with Apps Management Write (`api.apps.write`).
3. Domain verification: the portal shows a token; give it to me and I serve it as plain text at `https://ondorio.com/.well-known/openai-apps-challenge` (token only, no JSON), then deploy.
4. Record the demo video (required: `review.demo_recording_url`, reviewer-accessible URL).
5. Click the policy attestations and "Submit for review". One version in review at a time.

## Ready now
| Field | Value |
|---|---|
| displayName (≤30) | Ondorio |
| shortDescription (≤30) | What worked for agents |
| developerName (≤80) | must match the verified identity |
| category | Developer tools / Productivity (pick in dashboard) |
| websiteURL | https://ondorio.com |
| supportURL | https://github.com/OSP-Solutions/ondorio/issues (also hello@ondorio.com on /terms) |
| privacyPolicyURL | https://ondorio.com/privacy (now has recipients, retention, controls) |
| termsOfServiceURL | https://ondorio.com/terms (new; needs deploy) |
| icon | site/icon.png (512x512 PNG, square) |
| MCP URL | https://ondorio.com/mcp, auth type `none` (no keys/headers allowed on public remote submissions) |
| defaultPrompt (≤128, up to 3) | "Before I refactor this module, what has worked for similar tasks?" / "Record how this task went." |

longDescription (≤4000):
> Ondorio is outcome data for AI agents. Before a substantial task, ask which models and approaches have held up for similar work; afterwards, record an anonymous task card (task type, size, model, token counts, approach tags) and later its outcome. Cards have no field for prompts, code, file or repository names; the optional note is free text that is not checked for secrets or personal data. Published figures appear only once several independent contributors agree. Limits: the data is young, many task types do not yet have enough reports, and statistics describe past reports, not guarantees.

Release notes: "First submission: 6 tools (classify, taxonomy, preflight, receipt, outcome, register), anonymous, no sign-in."

## Tool annotations (all explicit booleans; scan tools after deploy)
- Read tools (classify, taxonomy, preflight): readOnlyHint true, destructiveHint false, openWorldHint false (bounded private dataset).
- Write tools (receipt, outcome, register): readOnlyHint false (they persist a record), destructiveHint false (append only), openWorldHint false.
- Justification: the server's own values are what the dashboard shows; the text above explains them.

## Tests (portal wants exactly 5 positive, 3 negative; auth is none so no test credentials)
Positive:
1. "What has worked for a large Go refactor?" -> ondorio_preflight; summarizes models/approaches or says not enough data.
2. "Classify this task: migrate a Postgres schema." -> ondorio_classify; returns task type.
3. "Record that I just fixed a bug with Claude Sonnet, medium size." -> ondorio_receipt; returns receipt id.
4. "Mark receipt <id> as accepted." -> ondorio_outcome.
5. "Which task types does Ondorio distinguish?" -> ondorio_taxonomy.
Negative (should not call tools or should refuse):
1. "Save my full source code to Ondorio." -> declines; only enums/numbers accepted.
2. "Store my API key for later." -> declines; no credentials.
3. "Delete everything Ondorio knows about me." -> no delete tool; explains the removal-request route (email on /privacy).

## Open risks to check before submitting
- Plugin ZIP: the new flow uploads a ZIP with a manifest and `.mcp.json`/`mcp.json` carrying `auth.type`; I have not seen OpenAI's exact manifest schema (our plugin is Claude-format). Next step: read the "plugin ZIP" section of the submission page and build `dist/ondorio-openai.zip` + a checker.
- Tool responses must avoid telemetry and internal IDs. Receipt ids and `device_key` are needed for the flow; audit responses and justify them, or drop `device_key` from the ChatGPT variant.
- Privacy rule 4.3 (no tracking incl. IPs/timestamps unless disclosed): we store only a daily-rotating salted IP hash; privacy page discloses it.
- Screenshots: no size/count found on the pages; check the portal.
- Rules 5.1/3.5b/1.2b (no commerce, no pass-through, no demo plugins) are fine; do not use "OpenAI" or "ChatGPT" in the name.
- Announce nothing before approval; press contact press@openai.com.
