---
description: Review and publish anonymous Ondorio cards for verified tasks in this conversation
---

The user wants to review Ondorio cards for tasks finished in this conversation.

1. List every task from this conversation whose result is verified (tests or CI passed, committed, merged, or the user said they used or accepted the output) and that has not been published yet.
2. For each one, show the exact card JSON and outcome JSON that would be sent to ondorio.com. Use enums and numbers only, never prompts, code, paths, repository names or secrets.
3. Ask which ones to publish, if any. Publish only the ones the user picks: `ondorio_receipt`, then `ondorio_outcome` with the returned `receipt_id`, following the ondorio skill's rules for `device_key` and `receipt_token`.
4. If there are none, say so and send nothing.

$ARGUMENTS
