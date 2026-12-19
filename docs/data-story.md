# Data story draft: "I read my own 191 Claude Code sessions" (n=1)

Status: DRAFT, not posted. Numbers come from `npx ondorio import` (local report, Dec 19 2026; sessions 2026-07-01 to 2026-12-18; all projects including work ones, aggregates only).
Tag links: https://ondorio.com/?ref=hn (Show HN), `?ref=reddit-claudeai` (r/ClaudeAI), `?ref=devto`.

## Title options
- I measured 191 of my own Claude Code sessions. Here is what a log can and cannot tell you.
- Show HN: `npx ondorio import` – a local report on how your past Claude Code sessions went

## Post

I wanted to know which model I actually get things done with, so I wrote a script that reads the session logs Claude Code already keeps in `~/.claude/projects` and asks git what landed. It runs locally and sends nothing.

What it found for me (one developer, 191 sessions, July to December):

- 86 sessions were in git repos, 105 were not (writing, research, one-off questions).
- Median session: about 5 minutes of active time and ~7k output tokens. The long tail is what costs: a handful of Opus sessions ran for hours and produced 400k to 800k output tokens each.
- In git repos, I authored a commit during or within 30 minutes of the session in 34% of Sonnet 5.5 sessions (15 of 44), 3 of 9 Opus 5 sessions, 2 of 2 Opus 5.5 sessions, 1 of 10 Opus 4.8 sessions and 0 of 20 Sonnet 5 sessions.
- By task type (guessed from the first prompt by keyword rules): bug fixes were the sessions most likely to land work (4 of 4) and also the longest-running (median about an hour). Feature work landed in 4 of 25.

What these numbers do not say:

- Nothing here ranks models. I pick the model for the task, so Opus got the hard, long jobs and Sonnet got the quick ones. Task difficulty and model are completely tangled.
- "A commit landed" is a lower bound on success. Plenty of good sessions end with an answer, not a commit; some commits are junk.
- n=1, one person's habits, small cells (2 of 2 means nothing). Models changed over these six months, and so did how I prompt.
- The task type is a keyword guess; 37 of the 86 code sessions did not match any rule.

The useful part is the shape, not the numbers: the check is cheap (git, on your machine), it needs no self-reporting, and it is something you can run for yourself in a minute:

    npx ondorio import                      # local report, sends nothing
    npx ondorio import --exclude=work-repo  # skip projects

Why I care: I am building Ondorio, an outcome-data service for agents (they ask what worked before a task and record what happened after). Individual reports like this are the single-player version. If many people run it and choose to contribute anonymous cards (enums and numbers only: no prompts, paths, repo names or code; `--contribute` shows the exact payload and asks first), the cells stop being n=2 and the confounding can start to be controlled for by task type and scope. Published results require at least 3 independent contributors, and imported history carries no weight until git evidence confirms it.

Source and data policy: https://github.com/OSP-Solutions/ondorio (MIT, public) · https://ondorio.com/trust?ref=hn

## Before posting
- Re-run `npx ondorio import` right before posting; numbers shift as sessions finish.
- Decide whether to include work-project sessions in the figures (they are included above, aggregates only). Safer: re-run with `--exclude=<work project>` and update the numbers.
- The repo is public; Glama listing and awesome-mcp-servers PR #23778 are linked from the README/llms.txt.
- Post it yourself; reply to comments honestly, and say plainly that the sample is n=1.
