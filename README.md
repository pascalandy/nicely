# Nicely

![Isometric drawing of a person at an oak desk under a lakeside roof pergola, reaching for pliers on a pegboard of tools beside terminal screens](docs/assets/hero-v2a.png)

A curated, multilingual CLI toolbox that humans and AI agents operate equally well. The command is `ncly`.

## Install

[Installation](docs/installation.md) installs `ncly` on macOS or Linux, with its shell completion and its providers.

## Set up your agent

Add this line to your agent instructions, such as `AGENTS.md` or `CLAUDE.md`:

```text
When asked to use nicely, run ncly skill view nicely
```

If your agent loads skills, also copy the folder of [the use-nicely skill](skills/use-nicely/SKILL.md) into its skills folder. Your agent then starts Nicely on its own when you ask for a job of a provider, such as converting a video.

## Use it

Ask your agent:

```text
Use nicely to <your task>.
```

For example: `Use nicely to transcribe https://www.youtube.com/watch?v=<id>`.

## Skills

The skills that ship with `ncly` teach an agent how to use it:

```console
$ ncly skill list
nicely:            Use before running any ncly command.
nicely-auth:       Use when an ncly command needs a key, or answers AUTH_MISSING, KEYRING_UNAVAILABLE, KEY_NOT_GRANTED, or TERMINAL_REQUIRED.
nicely-provider:   Use to distill a CLI or an HTTP API into an ncly provider, to extend a provider, or to review one.
nicely-providers:  Use to install, build, or remove an ncly provider.
nicely-runs:       Use before a recorded ncly command, or after the answer of one is lost.
```

An agent reads `nicely` before every call, and each provider ships a skill for its own commands. [Bundled skills](docs/commands.md#bundled-skills) says what each one teaches.

### Add a tool to Nicely

To propose a tool for Nicely, use the [official provider prompt](docs/official-provider.md).
In a Nicely checkout, you can also ask your agent to use [`distill-a-provider`](.agents/skills/distill-a-provider/SKILL.md).
For a new tool, a coordinator can [match the selection to your request](docs/north-star/contract/distillation-request.md) without asking you for a file hash.
Both entries follow the same eight steps. Without explicit permission, neither installs dependencies, reads production, installs permanently or publishes.
For a standalone repository, use `ncly skill view nicely-providers` instead.
Use [`just distill init`](docs/north-star/contract/distillation-attempts.md#start-or-restart-an-attempt) to prepare an isolated workspace for an approved selection.
Use [`just distill status`](docs/north-star/contract/distillation-status.md#status-response) to find the next action without running the provider.
Use [`just distill live qpdf`](docs/north-star/contract/distillation-verdict.md#live-evidence) to verify page counts and invalid PDF refusals in that workspace.
Use [`just distill review`](docs/north-star/contract/distillation-verdict.md#review-events) to check independent approval for the current commit.
Use [`just distill finish`](docs/north-star/contract/distillation-verdict.md#final-result) to verify all selected jobs without publishing.

A custom provider is one that you keep for yourself, in `~/.config/nicely/providers/<name>/` beside your config. [COR-642](docs/backlog/COR-642-custom-providers.md) brings it, with its own prompt.

## Status

Nicely is in early development. [The vision](docs/north-star/vision.md) explains what it is and why, and [the rolling-wave plan](plan/01-project.md) lists active and planned waves.

The current build brings:

- Help, the version, shell completion, and `ncly describe`, which gives the contract of each installed command
- Providers named `ncly-<slug>`, including independent jobs such as `ncly-video-convert`, and the bundled `skill` provider
- `ncly doctor`, which checks the machine, and `ncly auth`, which keeps the keys and their grants
- The `agent` provider, which runs one trusted task through Codex and records it
- The `transcript` provider, which transcribes one YouTube video with Deepgram, records the run, replays it, and stops cleanly on Ctrl-C
- `ncly run list` and `ncly run view`, which read the records of the runs
- The [provider template](docs/commands.md#provider-template), which creates a provider repository with its tests and recipes
- SDK checks that explain broken manifest rules and missing catalog IDs in English, with their repository file names

[The current build](docs/status.md) describes each command.

## Commands and providers

Start with `ncly --help`. Read the [commands and provider workflow](docs/commands.md), with the provider checks and the cancellation rules.

## Keys

A provider that calls a private or paid service, such as Deepgram for `ncly transcript`, needs a key.
Store it once in the keychain of your system, then let the provider receive it:

```sh
ncly auth login deepgram
ncly auth grant deepgram transcript
```

The keychain keeps the key encrypted, and `ncly auth status` says where each key comes from without printing it.
Nicely never writes a key into its config files.
A key in the variable `<SERVICE>_API_KEY`, such as `DEEPGRAM_API_KEY`, wins over the keychain.
So a secret store that passes its secrets to a command, such as `fnox exec`, needs no keychain.
It works over SSH, or on a machine without a desktop session.
The grant applies to that key too.

## Privacy

Nicely sends no telemetry. It contacts a service only when a command you run needs it, such as Deepgram for `ncly transcript`.

## Contributing

Issues and pull requests are welcome. [AGENTS.md](AGENTS.md) explains how changes are made.

On Linux, `just verify` uses a private D-Bus session and keyring for every step of its scratch run.
It needs `dbus-run-session` and `gnome-keyring-daemon`; a missing prerequisite stops the run.

## License

MIT. See [LICENSE](LICENSE).
