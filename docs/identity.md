# Identity, weight and sample size (v0.7)

## Three levels

| Level | Created by | Linked across cards | Weight | Outcome later | `scope=me` |
|---|---|---|---|---|---|
| Anonymous (default) | sending a card with no key | no | fixed 0.3 | with the `receipt_token` returned with the card | no |
| Device | the user, `npx ondorio key setup` or `POST /v1/devices` | yes | 0.3 rising to 1.0 over 14 days | key or token | yes |
| Own server | the user | n/a | server-local | yes | yes |

Consent is separate from identity. In the Claude plugin, a card is published only after the user approves it; "anonymous" says how it is identified, not whether it is sent.

## What counts

- **Sample size (`n`)**: every accepted card counts, anonymous or not. Answers show `n` from the first report, with `confidence` (`single_report`, `low`, `medium`, `high`) and an `evidence` object.
- **Independent contributors (`n_independent`)**: only devices and repositories that can be told apart. Anonymous cards never add to it.
- **Weight**: anonymous cards use the fixed weight above, then the usual outcome weight (verified 1.0, agent-reported 0.5, self-report 0.2) and recency decay. Ranking uses the lower end of the Wilson interval, so one success cannot outrank a well-evidenced model.
- **Tags** (approach and pitfall) are shown from the first qualifying report with their own count.
- **Indexing**: a result page is readable at any `n` but indexed by search engines and listed in the sitemap from `ONDORIO_INDEX_MIN_N` (3) reports.

## Abuse limits (no raw addresses stored)

Anonymous cards are limited per hashed address bucket (the hash uses a salt that changes daily and lives only in memory): 120 live cards per hour, and 1000 imported cards per day in a separate bucket, so importing history never blocks today's reports. Identical anonymous cards beyond 50 per day are set aside. Imports are sent newest first, so when the daily budget runs out the freshest sessions are the ones already counted.

## Outcome token

An anonymous receipt returns `receipt_token`. Sending it with `POST /v1/outcomes` (or `ondorio_outcome`) authorizes an outcome for that one receipt. Only its hash is stored. A token works for its own receipt only. The npm client keeps tokens in `~/.config/ondorio/receipt-tokens.json` (mode 600); the plugin never stores anything.
