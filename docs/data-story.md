# Data story draft: "I read my own 44 Claude Code sessions" (n=1)

Status: DRAFT, not posted. Numbers come from `npx ondorio import --exclude=<work projects>` (local report, Dec 19 2026; 44 sessions in personal projects, 2026-07-04 to 2026-12-18).
Tag links: https://ondorio.com/?ref=hn (Show HN), `?ref=reddit-claudeai` (r/ClaudeAI), `?ref=devto`.

## Title options
- I measured 44 of my own Claude Code sessions. Here is what a log can and cannot tell you.
- Show HN: `npx ondorio import` – a local report on how your past Claude Code sessions went

## Post

I wanted to know which model I actually get things done with, so I wrote a script that reads the session logs Claude Code already keeps in `~/.claude/projects` and asks git what landed. It runs locally and sends nothing.

What it found for me (one developer, 44 sessions in my personal projects, July to December; I excluded work projects from these figures):

- 41 sessions were in git repos, 3 were not.
- Typical sessions are short, but the long ones dominate cost: median active time was about 22 minutes for Sonnet 5.5 (35k output tokens) versus 1.6 to 1.9 hours for Opus 5 and Opus 5.5 (265k to 282k output tokens).
- In git repos, I authored a commit during or within 30 minutes of the session in 14 of 26 Sonnet 5.5 sessions (54%), 3 of 5 Opus 5 sessions, 2 of 2 Opus 5.5 sessions, 1 of 6 Opus 4.8 sessions and 0 of 2 Sonnet 5 sessions.
- By task type (guessed from the first prompt by keyword rules): bug fixes landed work in 4 of 4 sessions and were also long (median about an hour); features in 4 of 11; infra in 1 of 3. Tests and docs were 2 of 2 and 1 of 1.

What these numbers do not say:

- Nothing here ranks models. I pick the model for the task, so Opus got the hard, long jobs and Sonnet got the quick ones. Task difficulty and model are completely tangled.
- "A commit landed" is a lower bound on success. Plenty of good sessions end with an answer, not a commit; some commits are junk.
- n=1, one person's habits, small cells (2 of 2 and 4 of 4 mean very little). Models changed over these six months, and so did how I prompt.
- The task type is a keyword guess; 19 of the 41 code sessions did not match any rule.

The useful part is the shape, not the numbers: the check is cheap (git, on your machine), it needs no self-reporting, and it is something you can run for yourself in a minute:

    npx ondorio import                      # local report, sends nothing
    npx ondorio import --exclude=work-repo  # skip projects

Why I care: I am building Ondorio, an outcome-data service for agents (they ask what worked before a task and record what happened after). Individual reports like this are the single-player version. If many people run it and choose to contribute anonymous cards (enums and numbers only: no prompts, paths, repo names or code; `--contribute` shows the exact payload and asks first), the cells stop being n=2 and the confounding can start to be controlled for by task type and scope. Published results require at least 3 independent contributors, and imported history carries no weight until git evidence confirms it.

Source and data policy: https://github.com/OSP-Solutions/ondorio (MIT, public) · https://ondorio.com/trust?ref=hn

## Before posting
- Re-run `npx ondorio import` right before posting; numbers shift as sessions finish.
- Work projects (dev, dev/main, network-discovery) are excluded from the figures above; the venditel-be sessions are included (cleared as public by the author).
- The repo is public; Glama listing and awesome-mcp-servers PR #23778 are linked from the README/llms.txt.
- Post it yourself; reply to comments honestly, and say plainly that the sample is n=1.
