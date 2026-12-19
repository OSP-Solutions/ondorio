## Trust model (summary)
Responses contain only enums, numbers and curated tags. Contributor free text is stored but never returned. Advice needs several unrelated contributors; contributors are weighted by age and behaviour (new devices 0.3 rising to 1.0 over 14 days; devices with many quarantined receipts are down-weighted and stop counting as independent); one contributor's influence per model is capped; bursts, duplicates, implausible receipts and receipts with injection-like text are quarantined and excluded. Client-measured outcomes are strong claims the server cannot itself verify. Full page: https://ondorio.com/trust

## Install (summary)
`npx ondorio init [--hooks]`, `npx ondorio uninstall`, `npx ondorio classify "..."`, `npx ondorio preflight ...`, `npx ondorio status`, `npx ondorio settle`, `npx ondorio import`. Env: ONDORIO_MODE (cards|off), ONDORIO_KEY, ONDORIO_API. Full page: https://ondorio.com/docs
