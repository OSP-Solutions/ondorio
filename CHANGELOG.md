# Changelog

What changed, in plain words, newest first. One entry per released version; work not yet released goes under "Unreleased".

## Unreleased

## 0.7.5 - 2026-12-25

### Results you can trust more
- A model is recommended only from 3 reports, and only when it beats the runner-up and every other model with at least 3 reports.
- When a budget leaves just one model, the answer now says it was not compared with the others.
- A "partial" self-report counts as half a success instead of a failure.
- A commit undone by hand, with no revert message, no longer counts as survived.
- The same model reached through different providers is counted as one.
- Each result now shows what it rests on: checked successes, verified share, imported and unknown counts, provisional survivals, how many reports are behind cost and duration, how fresh it is, and the scoring rules version.
- Approach tags show how often they were tried and how often that worked.
- The weekly chart separates live reports from imported history.

### Receipts
- A card sent again after a timeout or server error is stored once, so the client now retries instead of dropping it.
- The sender is told when a card is set aside as a repeat, and repeats no longer lower a contributor's standing.
- The client says why it gave up on an unsent card.
- Two tasks sharing one key no longer take each other's duration.
- New optional fields: requested model, approval count, waiting time, earlier attempt, and whether the report came from a "Report one of these" link.

### Wording
- We no longer say that secrets are rejected or that cards never contain personal data. The optional note is free text and is not checked for them.

## 0.7.4 - 2026-12-25
- Fixed outcome, intake and abuse-limit bugs; scoring and contributor counting are stricter.

## 0.7.3 - 2026-12-23
- Each session keeps its own task timer and token counts.
- Better note filter; the client refuses unsigned answers from a server that signs.

## 0.7.2 - 2026-12-23
- Repository hashes use a secret salt; the state page says what it counts.

## 0.7.1 - 2026-12-23
- Unsent receipts are kept and sent later.
- A weaker outcome source can no longer overturn a stronger one; a lone model that mostly fails is not recommended.

## 0.7.0 - 2026-12-22
- Anonymous cards without a key, answers from the first report, personal scope, self-hosting.

## 0.6.0 - 2026-12-21
- Claude Code plugin: publishing is opt-in and only after verification.

## 0.5.9 - 2026-12-21
- The client shows your own receipts, time periods and a visible signature check.

## 0.5.8 - 2026-12-21
- Compare stacks, ranking by confidence interval, newer evidence counts more, feedback links.

## 0.5.0 to 0.5.7 - 2026-12-19 to 2026-12-21
- Connect page, Claude Code and Codex support, ChatGPT export import, git-checked survival, your-contributions page, redesigned site.

## 0.4.0 to 0.4.3 - 2026-12-19
- First public releases: importing past sessions, in batches.
