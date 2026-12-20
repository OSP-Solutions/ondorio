# Message to the first contributors (draft, not sent)

Send it yourself, one person at a time, to people who actually use Claude Code, Codex or a similar coding agent. Personalise the first line. Don't send it as a group blast or ask anyone to share it.

## Version 1: direct message

Hi [name], I built a small free tool and would value your honest feedback on it. It reads the Claude Code (or Codex) session logs already on your machine and checks git to see whether the work was still in your repo a week later. It prints a local report by model and task type, and it sends nothing.

    npx ondorio import

If the report is useful and you're comfortable, adding `--contribute` shows the exact anonymous cards first (task type, model, size buckets, a rounded date, git-checked outcome; no prompts, code, file paths or repo names) and asks before sending anything. I'm trying to get the first real results published, which needs at least 3 independent people per task type, so even one run helps.

What I'd most like to hear: was anything in the card something you wouldn't send, and was the report worth running? Repo (MIT): https://github.com/OSP-Solutions/ondorio. No pressure at all, and thank you either way.

## Version 2: short, for a chat

Hey [name], I made a free tool that reads your Claude Code session logs locally and checks git to see which work actually stuck: `npx ondorio import` (sends nothing). If you're willing, `--contribute` previews anonymous cards and asks before sending, and I need a few people for the first results. Would you try it and tell me what's confusing? https://github.com/OSP-Solutions/ondorio

## Who to ask

People who use a coding agent weekly and have git repos with some history, who will tell you plainly what felt off. Different people, different repos: results count independent contributors (the smaller of distinct devices and distinct repositories), so two people on the same repo or one person on two machines is not two voices.

## If they ask

- **What exactly is sent?** Only what `--contribute` previews, after they say yes. https://ondorio.com/privacy
- **Is my code uploaded?** No. Prompts, code, paths, repo names and commit messages never leave the machine; the repo is identified only by a salted hash.
- **Can I see what happened to my data?** Yes: `npx ondorio me` shows their receipts and which count.
- **Can I delete it?** The privacy page lists the removal contact; they keep an anonymous device key that identifies their data.
- **Does it need an account?** No.
- **How much time?** About a minute for the local report; the scan reads session logs and git, so a large history can take a little longer.

## After they run it

Ask what the report showed, what confused them, and whether they contributed. Thank them, and don't chase.
