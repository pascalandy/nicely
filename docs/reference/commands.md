# Commands and skills

What core commands, global flags, bundled skills, and cancellation rules does `ncly` provide?

Run `ncly --help` or `ncly describe --json` for the concise list of installed commands on your machine.
Run a runnable leaf command path such as `ncly describe qpdf check --json` for flags, arguments, effects, modes, config keys, and JSON Schema.

## Core commands

Core owns six entry points. Every other command comes from a bundled or external provider.

| Command | Purpose | Live lookup |
|---|---|---|
| `ncly auth` | Store, remove, grant, revoke, and inspect provider API keys | `ncly auth --help` |
| `ncly completion` | Print shell completion scripts for `bash`, `zsh`, and `fish` | `ncly completion --help` |
| `ncly describe` | Print installed commands, flags, requirements, and result JSON Schemas | `ncly describe --help` |
| `ncly doctor` | Check config files, installed providers, required programs, and key grants | `ncly doctor --help` |
| `ncly run` | List and inspect saved records of recorded provider operations | `ncly run --help` |
| `ncly skill` | Bundled provider that lists, views, and checks agent skills | `ncly skill --help` |

See [core-spec.md](core-spec.md) for the complete wire and flag specification of core commands.

## Global flags and modes

Every command accepts the global flags listed by `ncly --help` and defined in [Global flags](contract/global-flags.md):

- `--json` or `NCLY_JSON=1`: write one JSON answer line to stdout and errors to stderr (`--help`, `--version`, and `ncly completion` emit text)
- `--no-input` or `NCLY_NO_INPUT=1`: disable interactive terminal forms, including inside a pseudo-terminal
- `--lang <tag>` or `NCLY_LANG`: select the human-text language tag, such as `fr-CA`. Nicely ships English only, but a custom provider can ship its own translations
- `--no-color` or `NO_COLOR`: print plain text without terminal styling
- `-v` or `--verbose`: print step details on stderr
- `-h` / `--help` and `--version`: show help text or the running binary version

Commands that write or bill also support `--dry-run` and, for destructive actions, `--force`.
Recorded commands accept `--run-id <id>` so a repeated call replays verified work instead of billing twice.
See [Exit codes](contract/exit-codes.md) and [Error codes](contract/error-codes.md) for machine branching rules.

## Bundled skills

`ncly` bundles four skills through the `skill` provider.
Run `ncly skill list` to list bundled skills alongside installed provider skills and folders configured in `[skill] paths`.
Run `ncly skill view <name>` to read one skill.
Interactive terminal rendering strips frontmatter, while pipes and `--json` return raw Markdown.

| Skill | When to read it |
|---|---|
| `nicely` | Before running any `ncly` command |
| `nicely-auth` | When a command needs a key or returns `AUTH_MISSING`, `KEYRING_UNAVAILABLE`, `KEY_NOT_GRANTED`, or `TERMINAL_REQUIRED` |
| `nicely-providers` | To install, build, or remove a standalone provider or missing program prerequisites |
| `nicely-runs` | Before a recorded command or after a lost answer |

The [agent contract](contract.md) defines the envelope fields and recovery rules that these skills teach.

## Agents in both directions

Agents can call `ncly` without a terminal and request JSON. Failures give an error code and a fix.
[Modes](contract/modes.md) lists the steps that require a human at a terminal. [Output](contract/output.md) lists the exceptions to JSON output, such as `--help`.

`ncly` also runs agents through the [agent provider](../../providers/agent/spec.md). Its first capability runs one trusted Codex task, with model and effort settings. Additional harnesses and named profiles remain in [XT-106](ideas.md#deferred-work). Other providers compose through the same CLI when their own workflow needs it. [Transcript summary](ideas.md#deferred-work) remains deferred until a verified tools-off path exists.

Agents set `NCLY_NO_INPUT=1` and `NCLY_JSON=1`, then read the bundled `nicely` skill with `ncly skill view nicely`. They discover a command with `ncly describe`. They request a dry run before a command that writes or bills. The dry run checks what that invocation needs. For a recorded command, they choose a [run ID](contract/run-ids.md) before the call. After a lost answer, they can check the record before risking another charge.

`ncly doctor` checks the whole machine, during setup or when a dry run reports a problem that the agent cannot explain.
Each external provider ships a skill named after its slug. The [bundled skills](../../providers/skill/spec/nicely.md) teach the commands of core and the `skill` provider together.
Agents find commands in `ncly describe`, skills in `ncly skill list`, and codes in each provider's manifest.

| Source of truth | What it establishes |
|---|---|
| [Command declaration](core-spec.md#ncly-describe) | Installed capabilities, input constraints, result types, and supported modes |
| [Doctor](core-spec.md#ncly-doctor) | The machine's readiness, with free network checks only on request |
| [Dry run](contract/operations.md) | The invocation's plan, its readiness, and the checks that only execution can make |
| [Run inspection](core-spec.md#ncly-run) | Saved step evidence and `active`, which reports whether a process holds the run lock |
| Artifacts | The full output files, referenced by path and verified fingerprints |
| [Run ID](contract/run-ids.md) | The one run that a call names, so a repeated call verifies saved work before any further effect |

Commands with paid work or reusable partial results keep records. An agent inspects a recorded failure before choosing a recovery action. [Overall exit 75](contract/exit-codes.md) alone permits an automatic repeat of the same invocation. A saved status describes the operation's last recorded outcome. The execution lock establishes whether a process owns the run now.

Records and verified outputs retain useful work across sessions. The first recorded commands save one item and one paid step, with inspection and verified completion replay. [Explicit resume](ideas.md#core-ideas) waits for a workflow with reusable partial work. The SDK's record support owns records, locks, and result publication. The provider decides what to reuse or execute. Nicely needs no memory daemon, workflow interpreter, or generic engine for future domains. A record does not keep a process alive, and Nicely has no daemon or scheduler.

## Cancellation

A terminal hangup (SIGHUP) counts as SIGTERM unless the caller ignored SIGHUP, as `nohup` does.
When a user sends Ctrl-C (exit 130) or SIGTERM (exit 143), the host stops the provider and its descendants.
The host force-stops resistant child processes after 13 seconds, reserving a nominal 2 seconds for handler cleanup.
Force-stop and exit overhead share that reservation, and cleanup children can be force-stopped too.
An unfinished handler stops at the 15-second deadline and may leave private staging behind.
The signal answer then omits handler result data.
See [Cancellation](contract/programs-that-ncly-runs/cancellation.md) for the exact rules.
