# Ondorio plugin for Claude Code

Look up how similar AI tasks turned out, and, only if you approve, publish an anonymous card about a finished task once its result is verified.

Ondorio is early. Many kinds of work have few reports or none. Every figure shows how many reports and senders it rests on; until there are enough to compare, treat community figures as hints. [What happens to your data](https://ondorio.com/privacy#data).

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

## Anonymous by default, optional key

You do not need a key. A card published without one is anonymous: the server gives it a one-off identity, returns a `receipt_token` so the outcome can be added in the same approved publish, and counts the card toward results with reduced weight. Claude never saves a key or token.

If you want your own history (`ondorio_me`, or `scope: "me"` lookups that use only your cards), create a device key yourself with the Ondorio command-line client and keep it. Hosting your own server is documented in the repository (`docs/self-hosting.md`); this plugin always talks to ondorio.com.

Privacy policy: https://ondorio.com/privacy
Terms of service: https://ondorio.com/terms
Documentation: https://ondorio.com/docs
Support: https://ondorio.com/support (hello@ondorio.com)
Trust model and limits: https://ondorio.com/trust

## Install

    claude plugin marketplace add OSP-Solutions/ondorio
    claude plugin install ondorio@ondorio

## License

MIT.
