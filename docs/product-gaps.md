# Product gaps review (2026-12-19)

Goal: reach the widest audience, human and AI. Findings from testing every path, what was fixed, what is still open.

## Found and fixed
| Gap | Fix |
| --- | --- |
| Only developers could use it (npx, MCP or curl) | New `/try` browser form (classify, see what worked, record how it went) and `/start` path chooser; home page leads with both |
| Classifier hit 57% on 40 everyday prompts; whole life areas had no home (career, travel, food, shopping, health, legal, finance) | 3 new domains (career, personal, legal-finance), ~150 new phrases, accent folding, basic Spanish/French/German/Portuguese verbs, "compare/vs" biases to non-code; 55-case regression test passes (tuned on these cases, so expect real-world accuracy below that) |
| Receipts rejected for missing `v`, size or stack | `v` defaults to 2; normal size defaults to M; code stack defaults to `unknown`; outcome `source` defaults to `agent` |
| Tokens and duration mostly missing for casual users | Optional everywhere; duration inferred from the preflight-to-receipt gap (server, when the key is sent with preflight) or measured by the client; client reads token counts (numbers only) from the local Claude Code log; every value is tagged reported / measured / inferred; admin shows completeness |
| Docs were install-only | Docs rewritten by audience, added what-to-send table, how to read an answer, troubleshooting; per-page copy buttons, skip link, mobile checks |
| Edited and reuse signals collected but never shown | Shown per model on preflight and result pages |

## Open gaps (not done)
1. **Cold start**: no real data yet, so every answer is "no data" until 3 independent people report. Needs first real contributors; no fake data.
2. **Chat assistants cannot keep a device key** between conversations; the browser form keeps it in localStorage, connectors depend on the user's memory/instructions.
3. **Web form reports are self-reported** (weight 0.2), so normal-mode confidence grows slowly by design.
4. **Classifier is keyword-based**: English-first, no semantic understanding. Add misses from the admin Product tab to the lexicon; consider an optional small model later.
5. ~~Contact address missing on /privacy~~ fixed: /privacy lists a contact address (still no dedicated support channel).
6. **Token capture**: live receipts read Claude Code logs; `npx ondorio import` also reads Codex logs for past sessions. Cursor and chat apps do not expose usage locally. Cost is never estimated.
7. **No localisation of the site itself**; only the classifier understands a few non-English verbs.
8. **Browser form has no model picker beyond a suggestion list**; unusual model names must be typed.
