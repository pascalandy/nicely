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

## Cancellation

A terminal hangup (SIGHUP) counts as SIGTERM unless the caller ignored SIGHUP, as `nohup` does.
When a user sends Ctrl-C (exit 130) or SIGTERM (exit 143), the host stops the provider and its descendants.
The host force-stops resistant child processes after 13 seconds, reserving a nominal 2 seconds for handler cleanup.
Force-stop and exit overhead share that reservation, and cleanup children can be force-stopped too.
An unfinished handler stops at the 15-second deadline and may leave private staging behind.
The signal answer then omits handler result data.
See [Cancellation](contract/programs-that-ncly-runs/cancellation.md) for the exact rules.
