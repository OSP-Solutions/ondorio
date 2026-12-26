# Changelog

What changed, in plain words, newest first. One entry per released version; work not yet released goes under "Unreleased".

## Unreleased

## 0.9.0 - 2026-12-26

### Saying how much data there is
- Every lookup says how many reports and senders it rests on, how much comes from the largest sender, how big the whole dataset is, and whether models can be compared yet.
- Result pages and the try form show a success rate and a rank only from 3 reports with a known outcome and at least 2 senders; below that they show counts.
- The homepage, start and try pages say that the data is still early. The homepage example now looks like a real thin answer.
- Median cost says how many reports it comes from.
- The READMEs and the plugin description say that the data is still early.
- The MCP server, plugin skill and lookup command tell agents to give report and sender counts with any figure.

### Consistent numbers
- The homepage and the state page use the same figures: senders with a device key that have sent something, not every key ever created.

### Privacy and tools
- The privacy page has a table of what leaves your machine, what is stored, who sees it and how to remove it, and `init` says it in two lines.
- The npm client's outcome tool accepts `receipt_token` and `rewritten`, as the server does.

## 0.8.0 - 2026-12-26

### Scoring fixes
- A reported commit (including "Yes" on your contributions page) now counts as a reported success; it is not treated as git-checked.
- On the try form, light edits no longer record a result as failed, and you can say you rewrote much of it.
- Coding reports ignore the everyday-task answers "used" and "reused", so they can't hide a failed CI.
- A later rating or git check no longer erases other details reported earlier.
- Work committed just before a receipt is no longer reported as "not committed" because other files were still uncommitted.
- Renaming files later no longer makes earlier work look lost or rewritten.
- When git cannot measure whether a change is still there (for example a change that only deletes lines), nothing is reported instead of "survived".

### Wording and counts
- The site and docs now say accurately when results appear: from a single report, with a model recommended only from 3 reports, which may all come from one sender.
- Privacy wording is corrected: the optional note is not scanned, a keyless card cannot be deleted, and the server could work out a repository salt derived from `ONDORIO_KEY`.
- Result pages show what their figures rest on (reports, client-checked, repositories, devices); the API adds `n_repos` and `n_devices`.
- The state page counts senders with a device key only.
- "Your contributions" shows reports that add no weight because of the per-contributor limit or a missing outcome.
- Tool and agent docs are corrected: "had tests", "survived" and "CI passed" do not say that tests ran or the code works; measured duration includes waiting time.
- `import --contribute` lists everything it sends.

### Security and privacy
- You can now delete a single report: `ondorio delete <receipt_id> --yes`, `DELETE /v1/receipts/{id}`, or the button on "Your contributions". To correct a report, delete it and send it again. Receipt answers say how.
- The salt for repository hashes is no longer derived from `ONDORIO_KEY`, so the server cannot work it out. If you use `ONDORIO_KEY`, your repository hash changes once.
- Teams can set a shared secret, `ONDORIO_REPO_SALT`, so one repository counts once across their machines. The secret is never sent.
- The client refuses signed answers more than an hour old.
- One device can no longer gain extra weight by sending many repository hashes; a team sharing one key is now capped as one contributor.
- One sender can no longer use up the daily allowance for identical keyless cards for everyone.
- A low-reputation mark now looks only at the last 30 days, so a device can recover.

### Fixes to results and reports
- A model is recommended only from 3 reports with a known outcome, from at least 2 senders (all keyless cards together count as one). Some earlier recommendations may disappear.
- Reporting only how much you changed an output now counts: under half is a success, half or more a failure.
- Reports with an unknown outcome no longer make old results look fresh, and "single_report" now means exactly one report.
- A lookup for "other" work without a mode now reads everyday-task data. Progress toward a listed kind of work counts to 3.
- An unreadable stack name no longer rejects a receipt. A note with a link or instruction-like text is removed instead of setting the whole receipt aside.
- Bursts of reports no longer lower your device's standing, and "Your contributions" says why when your weight is reduced.
- An outcome that changes nothing is kept and reported as not used; results show how many reports had conflicting answers.
- The model name is also kept as you wrote it, and results list the release dates they combine.
- Receipts can carry the model and harness version seen in the session log. They are never shown to others.
- The client shows the rating link, dropped tags, renamed stack names and how to delete a receipt.
- A commit counts as your task's work only if you made it and it holds a good part of the changes. Reviews are no longer checked in git.
- "Not committed" is corrected if you commit within 30 days, and is not reported when the work may already be committed.
- Task size counts only what changed since preflight.
- If your main branch has required checks, only those decide whether CI passed, and a passing rerun replaces a failure. Merges are picked up for up to 30 days.
- Only reverts in the first week count against "survived", and work that was put back is not counted as lost.
- A rejected receipt keeps its duration and token counts.
- `settle` also checks your other repositories with pending work, and no longer loses an unsent card when a clone is deleted.

### Receipts and results: more detail (server)
- The answer to a report says whether it counts and, if not, why. Public stats total the set-aside reasons.
- You can label a report with your own reference and get it back in the answer.
- A lookup returns a run id; sending it back times the task correctly, also without a key. Public stats show lookups against reports per task type.
- Reports and results can carry optional details, such as why a figure is missing or why a check has no result. A bad value is left out, not rejected.
- A rating link takes an answer for up to 90 days; after 7 days it counts less.
- "Your contributions" data shows who sent each result and when.
- A few other common names for duration, token and cost fields are accepted.
- Answers count where approaches came from, including "not stated".
- The privacy page lists everything newly stored.

### Answers and pages
- Answers show the recommendation with how many reports and senders it rests on, and how many senders are behind the whole answer.
- Reports older than 180 days no longer count toward a recommendation, and a stale result shows lower confidence.
- You can ask to leave imported, self-reported or not-yet-rechecked reports out of the success rate, to recommend only from git-checked reports, and to see the counts behind each figure.
- Answers say what "success" means, when they were computed, what your query was widened past, which models are untested for the task, and how many approaches or pitfalls were not listed.
- Times measured or sent by you are shown apart from times the server estimated, with waiting time, a 90th percentile and a mark on medians from very few reports.
- With a budget, answers show which models have no known cost, and you can choose to keep them.
- A receipt answer shows how your model compares with others for that task type.
- A missing stack or size is recorded as missing instead of as "unknown".
- The weekly chart on the state page separates live and imported receipts.
- One address can create at most 20 device keys per day.
- The admin page shows bursts of new keys or keyless cards, overdue checks, and how much work falls into "other".

### Client: more detail
- Results say why CI is unknown, and GitLab results are read with `glab`.
- Results say how a commit was matched to the task, including by a commit trailer you already use.
- Survival reports the share of lines gone, how it was measured, how busy the repository was, and whether the work changed later. Lines moved to another file are no longer counted as lost.
- Closed entries keep a reason, shown in `ondorio status`, along with cards that were given up on.
- Cards say why duration or tokens are missing, which test files exist, who set the size and which client version made them.
- Token counts show cache writes and what was counted, and are now measured in Codex too.
- Parallel tasks in one session keep their own timing.
- Files marked `linguist-generated` no longer count toward task size.
- New: `ondorio receipt --preview`, `ondorio decline`, your own `reference` on receipts, and more optional card fields.
- The number of lost and declined cards is sent with your next card; nothing about their content is.
- An older server still accepts cards: they are resent without the new fields.

### Security fixes found in review
- Data controlled by a repository no longer decides where the client runs git, and git hooks and filesystem monitors are off in its calls.
- A repository could ship a queued-card file that `settle` sent under your device key. Such a file is now ignored if git tracks it. In folders without git, a card queued by an older version is kept and listed by `ondorio status`, but not sent.
- `init` and line counting no longer follow links out of the repository, and the client no longer runs a `git` or `gh` found inside the project.
- Text from the server is no longer passed to agents as instructions; the client writes those sentences itself.
- Stashed work is no longer closed for good as not committed.
- Repeating one outcome report many times can no longer slow the server down.
- All keyless cards together now count as at most one sender.
- The privacy page lists every stored field.
- `ondorio delete` explains when a server cannot delete single receipts.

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
