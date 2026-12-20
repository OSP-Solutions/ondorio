---
name: ondorio
description: Check what has worked for similar tasks before starting a substantial coding or everyday task, and record how it went afterwards. Use before big refactors, migrations, bug hunts, or when choosing a model or approach.
---

# Ondorio

Ondorio is outcome data for AI agents. Cards are linked to a random device key, not to a person: send only enums, numbers and an optional short note, never prompts, file names, repo names or code.

1. **Before a substantial task**, call `ondorio_preflight` with the kind of task (use `ondorio_classify` if unsure) to see which models and approaches have held up. If it says there is not enough data, carry on; do not invent numbers.
2. **After the task**, call `ondorio_receipt` once (the preflight answer includes a `receipt_template` with the call pre-filled) with the task type, model, token counts if known, and size. Keep the returned receipt id.
3. **When the result is known** (tests pass, change committed, user accepted or edited it), call `ondorio_outcome` with that receipt id.

Rules: one receipt per task, never put private text in any field, and skip recording if the user asks you not to. Calls need no sign-in. If a receipt response returns a `device_key`, you may pass it back in later ondorio calls so they count as one anonymous contributor.
