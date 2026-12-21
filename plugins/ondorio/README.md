# Ondorio plugin for Claude Code

Look up how similar AI tasks turned out, and, only if you approve, publish an anonymous card about a finished task once its result is verified.

**Nothing is sent automatically.** The plugin never records a task on its own. When a task's result is verified (tests pass, the change is committed, or you say you used the output), Claude shows you the exact card it would send and asks. Say no, or ignore it, and nothing is sent.

## What this plugin contains

- **MCP server** (`.mcp.json`): `https://ondorio.com/mcp` (Streamable HTTP, no sign-in).
  - Read-only: `ondorio_preflight`, `ondorio_classify`, `ondorio_taxonomy`, `ondorio_me`
  - Write, used only after you approve a card: `ondorio_receipt`, `ondorio_outcome`, `ondorio_register`
- **Skill** (`skills/ondorio/SKILL.md`): Claude runs lookups only when you ask, keeps draft cards in the conversation, and asks before publishing anything.
- **Commands**
  - `/ondorio:lookup <task>`: read-only lookup of what has worked for similar tasks
  - `/ondorio:publish`: review the verified draft cards from this conversation and publish the ones you pick

The plugin has no hooks, runs no local commands, writes no files and installs nothing.

## How publishing works

1. While Claude works, it may keep a draft card in the conversation. Nothing is sent.
2. Once the result is verified, Claude shows you the full card and outcome as JSON and asks whether to publish.
3. Only on your explicit yes does it call `ondorio_receipt` and `ondorio_outcome`.
4. You can also publish later in the same conversation with `/ondorio:publish`. Drafts are not saved anywhere and disappear when the conversation ends.

## What a card contains

Enums and numbers only: task type and subtype, size buckets, stack names, model, harness, token counts if known, and the outcome (committed, CI passed, accepted, and so on). Never prompts, code, file names, paths, repository names or secrets.

## Lookups

`ondorio_preflight` sends enum fields describing a task and returns aggregate results. `ondorio_classify` sends a one-sentence task description, which the server scores and discards. Claude runs lookups only when you ask, or after offering and getting your yes.

## Device key

Each published card is linked to a random anonymous device key, of which the server stores only a hash. Claude never saves the key. If you publish without one, a new key is created and shown to you once. Keep it if you want to list your cards with `ondorio_me`, group later cards as one contributor, or delete your data. Without a key, each card stands alone and carries less weight.

Privacy policy: https://ondorio.com/privacy
Trust model and limits: https://ondorio.com/trust

## Install

    claude plugin marketplace add OSP-Solutions/ondorio
    claude plugin install ondorio@ondorio

## License

MIT.
