# Current build

This page answers what the current build of `ncly` does, command by command. [README.md](../README.md#status) gives one line for each part, and [the backlog queue](backlog/README.md#queue) lists the work in order. A card that changes what a user sees adds its line to README.md and its detail here. The build also establishes the JSON error contract, configuration, and English message catalog.

## Commands and providers

The current build implements help, the version, shell completion, and `ncly describe`. `ncly describe` lists the installed commands, core's and each provider's, with their summaries. For one command, it gives the arguments, flags, effects, modes, and requirements, and the JSON Schema of its answers. It also gives each config value that the command reads, and where that value comes from.

`ncly` finds the providers named `ncly-<domain>` in `~/.local/share/nicely/extensions/` and in `PATH`. It shows their help and completion from their manifests. It starts them with a call that it has checked against their declared arguments, flags, and flag groups. It checks their JSON answer before passing it on, and stops them and their child processes on Ctrl-C.

It bundles the `skill` provider. `ncly skill list` lists the skills in the folders that `[skill] paths` names in the config, and the skill of each installed provider. It also lists the bundled `nicely` skill, its topic skills, and `nicely-provider`, which teaches the distillation of a tool into a provider. `ncly skill view <name>` prints one of them without its frontmatter, and a terminal shows it as styled Markdown. Shell completion suggests the names of the skills after `ncly skill view`. A provider's argument or flag can complete from one of its list commands.

## Doctor

`ncly doctor` checks the machine and reports on stdout. It says whether the config files parse and warns about [unknown config keys](north-star/contract/configuration.md). It lists each provider that it finds, and the one that hides another. It checks the programs that each provider requires, and names the install command of a missing or too old one. Doctor installs nothing. An agent that follows the `nicely-providers` skill runs an install command that needs no sudo, once the user agrees. Then it runs each provider's status command, such as `ncly skill status`, which checks the skill folders, names, and files.

Last, its `auth` component gives the verdict of `ncly auth status`. It checks that the keychain answers, and that each grant still names a provider that declares its key. It also checks that each declared key is in its variable or the keychain, and granted to each provider that needs it.

## Keys

`ncly auth status` lists the keys that the installed providers declare, without printing any key. It says whether each one comes from its environment variable, such as `DEEPGRAM_API_KEY`, or from the OS keychain. It also says which providers hold its grant. `ncly auth login <service>` stores a key in the keychain, from a masked field that never shows it or from `--stdin`. `ncly auth logout <service>` removes it, and both ask for a typed `[y/N]` before they replace or remove a key.

`ncly auth grant <service> <domain>` lets the installed provider of a domain receive a key. A human confirms each grant with a typed `[y/N]` in a terminal. `ncly auth revoke <service> <domain>` takes the grant back. A grant holds the path where `ncly` found the provider. Another `ncly-<domain>` earlier in `PATH` therefore inherits nothing, and granting to it asks again with both paths. A Homebrew upgrade behind the same link keeps the grant.

Core passes a provider only the keys that a human granted to it at its path, from their variables or the keychain. It names each declared key that it does not pass in `NCLY_MISSING_KEYS`, with its code. The provider answers that code when it needs that key:

- `KEY_NOT_GRANTED`, with the grant command to run, for a key that no human granted
- `AUTH_MISSING` or `KEYRING_UNAVAILABLE` for a key that neither its variable nor the keychain gives

A provider that runs without a key can mark it optional in its manifest, such as a harness that falls back to its own login. `status` and doctor then pass that key when it is missing or not granted, unless another provider needs it. `ncly describe` says which keys are optional. Completion suggests the declared services after each of them, then the domains of `grant` and `revoke`.

## Forms and styles

In a terminal, a call that lacks a required value opens a form that asks only for what it lacks. The call then prints the equivalent command after `Next time:`. Elsewhere, the call fails with the full command as its hint. On a terminal, `skill list`, `auth status`, and the doctor report are styled, and a pipe gets the same text without the styles.

## agent

From a checkout, `just install` puts `ncly` in `~/.local/bin/` and the `agent` provider in `~/.local/share/nicely/extensions/`. `just install agent` installs the provider alone. `ncly doctor agent` checks that Codex 0.162.1 or later is installed.

`ncly agent run <task> --tools --model <id> --dry-run` checks one trusted task, the folder, and Codex. It also checks the model and effort from its flags or the `[agent]` table of the config. It then shows the invocation of Codex without starting it. It refuses with `AGENT_DEPTH_LIMIT` a call that already runs inside `[agent] max_depth` agents, 2 by default, as `NCLY_AGENT_DEPTH` counts them. It gives Codex that depth plus one.

Without `--dry-run`, it runs the task under the ID of `--run-id`, or one that it generates. It keeps a record of the run in `~/.local/state/nicely/runs/`. It saves the record before Codex starts, then the answer of Codex in `answer.txt`, before it prints that answer. When that run completed, the same call with the same `--run-id` prints that saved answer again and starts no Codex. When the call stopped before it saved its intent, the same call runs the task. A call whose run may have started a paid task without a saved answer starts no other one.

`--timeout`, 5 minutes by default, bounds the whole call. Ctrl-C, SIGTERM, and the timeout stop Codex and its child processes, and the record says what happened. A step `failed` ran no task. A step `unknown` may have billed, so the same call then starts nothing.

## transcript

[Transcript](status/transcript.md) describes its checks, transcription, replay, and cancellation.

## qpdf

`just install qpdf` installs the provider. `ncly doctor qpdf` checks that qpdf 12.4.2 or later is installed.
Its commands read a PDF, or write a new PDF with `-o`, and keep the input.
Each command that writes has a dry run, and replaces a file only with `--force` or a yes in a terminal.
A password comes from the first line of a file, never from a flag.
`ncly skill view qpdf` says when to use each command.

## Runs

`ncly run list` lists the saved runs, newest first, by command path, item key, or start time, without an index. It marks the ones that a process holds now. `ncly run view <run-id>` shows one record, its steps, artifacts, and errors, and whether a process holds it, without starting any work.

## Provider template

`copier.yml` and `template/` hold the provider template. With the Copier that the template pins, an agent creates the repository of a provider outside Nicely, as the `nicely-providers` skill shows. Its example command, `inspect`, runs a Python worker through `sdk/wrap`, and its scenarios cover each failure of a wrapped program. In that repository, `just check` runs the checks and the test kit, and `just install` installs the provider. `just update <version>` carries the repository to another Nicely version, and stops before `go get` on a conflict. Its `README.md` gives a user the commands that install a release tag, and its `AGENTS.md` gives the release steps.

`just finish` checks the provider's `spec.md` and reads its intake and reviews only in the typed records `intake.toml` and `review.toml`.
It rejects open findings and a generated view that differs from its records.
`just signoff` runs it and repeats the recorded first failing scenario before signing the commit.
An existing provider adopts it through `just update`, then starts its first build after the update commit.
[Finish gate](north-star/contract/finish-gate.md) lists the checks.

## Verification and queue

[COR-104](backlog/COR-104-verification-map.md) delivered T1 through T9 in core and the template.
The SDK now provides analyzers, [owned runs](north-star/contract/owned-runs.md), typed build records, acceptance checks, publication checks, and the TLC runner.
Video-convert adopted the loop through [COR-104-T10](backlog/COR-104-verification-map.md#cor-104-t10-video-convert-adopts-the-loop).
Its signoff and release passed on 2026-11-04. Pascal's UAT and the gate review remain pending under COR-104's After.

The queue is COR-106 looks and themes, then COR-102 Canadian French, then COR-105 AUR package.
COR-106-T1 waits on Pascal's pick from the mockup `nicely-look-themes`, and `just next` serves COR-106-T2.
COR-105-T1 waits on Pascal's AUR account and release key.
After COR-102 ships, XT-602 returns for one small useful slice through the loop.
