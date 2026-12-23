# Nicely verification map

This folder is the maintained source for verifying what a user of `ncly` sees. Read this index before driving `ncly`, then use the file of each feature as its recipe.

## Baseline preconditions

- A run from `just verify`, whose folder `$run` holds `scratch/bin/ncly`
- The Doctor step of [SKILL.md](../SKILL.md#doctor) passed for this run
- Each command runs through `just verify step "$run" <feature> <ncly args...>`, or `just verify tmux` for a terminal inside tmux, from the root of the checkout

## Driving conventions

- Start each feature from a new run, unless its preconditions say otherwise
- Copy each command as it is written, flags and quotes included
- Read machine values from `--json` answers, and human text from the run without `--json`
- Check the exit code of every step against the one the feature names: a report that finds a problem exits 78, and that is its expected result
- Read stdout, stderr, and the exit code of a step from its transcript. A `tmux` call records what the terminal showed instead, stdout and stderr together

## Proof and skip reporting

- A proof quotes the call, its stdout, its stderr, or for a `tmux` call what the terminal showed, and its exit code, from `just verify quote`, which holds only the `ncly` calls of `step` and `tmux`. Report the output of `prepare` and of a check outside `ncly`, such as `grep`, beside the quote
- A write is proved by a second command that reads its result
- Report an unreachable step with the command that failed and the precondition that it lacked
- Never report a step as verified through another entry point than the one it names

## Feature entry contract

Each feature file starts with an H1 title and one paragraph about what the user sees. Four H2 sections follow, in this order:

1. `Sub-features` lists short IDs, one line each
2. `How to get to it (user POV)` lists every command that reaches the feature
3. `Driving it with verify.sh` starts with `Preconditions:`, then pairs each user action with its exact command and its observable result
4. `Gotchas` lists the traps that waste or invalidate a run

## Features

- [shared-domains.md](shared-domains.md) covers named roots, shared discovery, help, describe, completion, skills, config ownership, doctor, and grants
- [language.md](language.md) covers language selection, precedence, fallback, Chinese scripts, JSON invariance, aligned tables, and localized terminal confirmations
- [hello.md](hello.md) covers the installed external Go fixture provider: discovery, help, answers, errors, reports, describe, its skill, doctor, and bounded handler cleanup of private staging
- [auth.md](auth.md) covers `ncly auth` against the real keychain with a test service and a fake key. It checks status, grants, login, logout, grant, revoke, masked terminal input, doctor, and fake-key cleanup
- [terminal.md](terminal.md) covers `ncly` on a real terminal inside tmux, whose server does not answer: the version and the root help answer at once
- [agent.md](agent.md) covers `just install` in the scratch home and the installed `agent` provider, with a counted stub Codex. It covers discovery, help, the skill, the Codex check of doctor, and the dry run of `ncly agent run`. It also covers the depth limit and one recorded run with its saved answer
- [transcript.md](transcript.md) covers the installed `transcript` provider, with the real `uv` and Python. It drives discovery, help, doctor, its skill, the refusals, and the dry run
- [transcript-run.md](transcript-run.md) goes on in the run of `transcript.md`. It drives a grant in a terminal, a run with a fake key, its record, the calls after it, and a Ctrl-C
- [providers-skill.md](providers-skill.md) covers the `nicely-providers` skill: the commands that create a provider repository, install a provider at a release tag, and remove one
- [template.md](template.md) covers the provider template, rendered as the provider `probe` and installed in the scratch home. It drives discovery, help, `probe inspect` and its usage error, describe, the skill, and doctor
- [publication-helpers.md](publication-helpers.md) goes on in the run of `template.md`. It drives `keeps` and `without` of the test kit in a scenario of the rendered repository, on Linux
