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

### Distill a tool into a provider

A provider gives `ncly` the commands of one tool, such as a CLI or an HTTP API. You can build one for any tool, in a checkout of this repository, with Go, `just`, and an agent that has a shell. Paste this prompt into your agent, then fill in its Tool line:

```text
Use Nicely to build my own ncly provider for a tool.

Tool: <a CLI or an HTTP API, such as qpdf or the Open-Meteo API>
Jobs: all
Consent: install what the tool needs without sudo, and test its read-only jobs on production when it has no sandbox, within its published limits

- If the Tool line is empty or still holds angle brackets, ask me which tool, then wait
- Work in my checkout of https://github.com/pascalandy/nicely. If I have none, ask me where to clone it. Read its AGENTS.md first
- If the latest origin/main already holds `providers/<name>/`, with the name that the skill gives the provider, stop and tell me: that provider exists
- Make a new worktree and branch from the latest origin/main, named after the tool. If that folder or that branch exists, stop and tell me. Change the repository only in that worktree
- Read `ncly skill view nicely`. Then follow `providers/skill/nicely-provider/SKILL.md` of the worktree: its eight steps, in order, with my Jobs and Consent lines
- After step 8, run `just install <tool>` in the worktree, then show me `ncly describe <tool> --json`. Open a pull request to Nicely only if I ask
```

The agent follows the `nicely-provider` skill of your checkout, and asks no question during the run. `Jobs: all` builds each job of the tool. To build fewer, replace `all` with what you want, in your words. The `Consent` line lets the agent install what the tool needs, and test a service that has no sandbox. Delete it to keep both decisions for yourself. The agent ends with what only you can do, such as storing a key with `ncly auth login` and granting it with `ncly auth grant`. The provider stays on your branch. To get a newer Nicely, rebase that branch, then run `just install <tool>` again.

## Status

Nicely is in early development. [The vision](docs/north-star/vision.md) explains what it is and why, and [the backlog queue](docs/backlog/README.md#queue) lists the work in order.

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

## Privacy

Nicely sends no telemetry. It contacts a service only when a command you run needs it, such as Deepgram for `ncly transcript`.

## Contributing

Issues and pull requests are welcome. [AGENTS.md](AGENTS.md) explains how changes are made.

On Linux, `just verify` uses a private D-Bus session and keyring for every step of its scratch run.
It needs `dbus-run-session` and `gnome-keyring-daemon`; a missing prerequisite stops the run.

## License

MIT. See [LICENSE](LICENSE).
