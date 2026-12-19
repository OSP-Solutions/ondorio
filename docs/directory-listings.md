# Directory listing drafts (Claude connectors, OpenAI plugins)

Submit under your own account. Nothing here has been submitted. Re-check each form's current fields before pasting; requirements were read from vendor docs on 2026-12-19.

## Shared facts

- Name: **Ondorio**
- MCP URL: `https://ondorio.com/mcp` (streamable HTTP, no authentication)
- Website: https://ondorio.com · Connect guide: https://ondorio.com/connect · Docs: https://ondorio.com/docs
- Privacy policy: https://ondorio.com/privacy · Source (MIT): https://github.com/OSP-Solutions/ondorio
- Support contact: askcelesta@gmail.com (the current privacy contact; swap in a dedicated address if you make one)
- Icon: `docs/producthunt/logo-240.png` (also https://ondorio.com/favicon.svg)
- Categories (1-5): Developer tools, Productivity, Data and analytics
- Tools (all annotated; `readOnlyHint` true for preflight, classify, taxonomy; false for receipt, outcome, register; `destructiveHint` false everywhere; `openWorldHint` false):
  `ondorio_preflight` "Look up what worked", `ondorio_classify` "Classify a task", `ondorio_receipt` "Record a finished task", `ondorio_outcome` "Report what happened", `ondorio_register` "Get a device key", `ondorio_taxonomy` "List allowed values". Longest name is 17 characters.

## Short description (about 120 characters)

Ask which models and approaches have actually worked for a task, then record how yours went. Anonymous, no account.

## Long description

Ondorio is outcome data for AI agents. Before a task, the assistant asks what has worked for similar work: which models and approaches held up, with the number of independent contributors behind every figure. After the task it records a receipt made only of enums and numbers (task type, model, size, result). Later it reports what happened: for coding work, git and CI results are checked; for everyday work, whether the result was accepted, edited or reused.

No account or sign-in. Write tools use an anonymous device key. Receipts never contain prompts, file or repo names, code or personal text. Results are shown only when at least 3 independent contributors back them, and a trust layer limits bursts, duplicates and self-reinforcing advice. Open source (MIT).

## Example prompts (Claude asks for at least 3)

1. "Use Ondorio to check what has worked for fixing a bug in a React app before you start."
2. "I just finished drafting a cover letter with this model. Record that it worked, using Ondorio."
3. "Ask Ondorio which model handles database migrations best, and tell me how many people that is based on."
4. "Use Ondorio to classify this task: summarize a long contract and list the risks."

## Claude directory (https://claude.ai/directory/manage, Submit new, MCP connector)

- Needs a paid plan. Server type: remote HTTPS, no OAuth.
- Fields: name, URL above, descriptions above, tool titles and annotations (already served), docs and privacy URLs, support contact, icon, categories, 3+ example prompts, 7 compliance acknowledgements (read each yourself before ticking).
- Reviewer note to paste: "No authentication by design. Write tools accept an anonymous device key from ondorio_register, so a reviewer can try everything with no account. Read tools return 'not enough data' until 3 independent contributors exist for a task type; that is expected, not an error."

## OpenAI plugin directory (platform.openai.com/plugins)

- Needs a verified organization, so this only works from an account that can verify OSP Solutions (or whichever entity owns ondorio.com).
- Fields: name, MCP URL, descriptions, company URL (https://ondorio.com), privacy URL, support contact, accurate tool annotations (served), test prompts (use the four above), authentication: none.
- Write tools will prompt for user confirmation in ChatGPT by design; mention this in the notes so reviewers expect it.
- Documented for Business, Enterprise and Edu; check whether directory listing is open to your plan before spending time.

## Before submitting

- Confirm the support address you want public.
- `curl -s https://ondorio.com/mcp -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' -H 'content-type: application/json'` should show titles and annotations (it does as of 0.5.0).
