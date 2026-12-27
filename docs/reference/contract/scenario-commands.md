# Scenario commands

This part says which commands a scenario of a provider repository uses, and what each command of the kit checks.
[Test kit](test-kit.md) says how the kit runs the scenarios.

A scenario uses the commands of [testscript](https://pkg.go.dev/github.com/rogpeppe/go-internal/testscript), and these ones of the kit:

| Command | What it does |
|---|---|
| `ncly <arg>...` | Runs `ncly`, which exits 0, or another code after `!`, and checks the answer |
| `ncly-<slug> <arg>...` | Runs the provider directly, the same way |
| `exits <code> <command> <arg>...` | Runs a command, these two included, and checks its exact exit code |
| `signal INT\|TERM <marker> <command> <arg>...` | Waits for a new marker, signals the host, and checks its exit and answer |
| `survives <file>...` | Requires these finished files at the next signal's marker and unchanged after its exit |
| `appears <marker> <path> <command> <arg>...` | Creates a new file at the marker, and requires a failed run that keeps that file |
| `protect <path>...` | Selects files, folders, or absent paths that the next `signal`, `appears`, `keeps`, or `holds` call and subsequent `refuses` calls must keep unchanged |
| `refuses <code> <command> <arg>...` | Requires the same refusal code and exit in a dry run and a run |
| `predicts <command> <arg>...` | Requires a successful dry run that changes no file, then a run that publishes what it predicted |
| `reads [-case <case>] [-private <text>]... <output> <reference> <bad> <reader> <arg>...` | Reads the output with an independent reader, compares the reference, and requires the bad variant to fail, as [Acceptance cases](acceptance-cases.md) says |
| `keeps <exit> <command> <arg>...` | Runs any call, and checks its exact exit, the protected paths, and its children |
| `holds <marker> <path> <command> <arg>...` | Checks the public path while the worker waits at the marker, then the commit |
| `without <operation> <check> <arg>...` | Runs `refuses`, `predicts`, `appears`, or `keeps` on Linux, where the guard refuses that operation |
| `grant <service>` | Grants the key of a declared service to the provider at its scratch path |
| `fake <name>` | Puts the fake child in `$WORK/bin`, first in `PATH`, under the name `name` |

The fake child runs the actions of `$WORK/bin/<name>.fake`, one per line: `stdout <text>`, `stderr <text>`, `stdin`, `env`, `sleep <duration>`, and `exit <code>`. `env` writes the names of its variables, never a value. The package comment of `sdk/providertest/fake` defines each action.

`signal`, `appears`, `refuses`, `predicts`, `keeps`, and `holds` accept only registered `ncly` and `ncly-<slug>` calls of runnable commands.
They enable JSON and non-interactive mode, and validate each answer through `Coverage.Observe`.
Explicit flags that disable JSON or non-interactive mode are refused.
These commands leave the last call's streams available to `stdout` and `stderr` assertions.
Their `ncly` calls use the registered host's absolute path, even when a scenario replaces `PATH`.

`signal` runs the host in the foreground, without a shell cleanup command supplying its result.
Its marker must not exist before the call.
It waits up to 10 seconds for a regular marker file, then sends the signal to the host process.
The exit deadline allows `runner.Cleanup`, `runner.DrainLimit`, and a three-second scheduling margin after the signal.
The host starts in its own process group, which the kit kills on timeout or failure.
Stream draining stops within `runner.DrainLimit` after the host exits, even when a child keeps a stream open.
INT requires exit 130 and `INTERRUPTED`; TERM requires exit 143 and `TERMINATED`.
`survives` selects files for one signal call, including files that the call finishes before its marker.
Their bytes and permissions must remain unchanged after the host exits.

`refuses` requires a command with a declared dry run and arguments without dry-run flags.
It adds `--dry-run` for the first call and uses the original arguments for the second call.
Both calls receive the same stdin bytes.
Both calls must fail with the requested leading error code and the same nonzero exit code.
Each call must preserve the protected paths, including absent paths and each folder's contents.
The comparison records symbolic links without following them.
Nicely's cache stays unprotected unless a scenario selects its path.
Select inputs and possible outputs with `protect` before each refusal group.

A `protect` selection applies to each later `refuses` call, until the next `protect` call replaces it.
It also applies to the next `signal`, `appears`, `keeps`, or `holds` call, which ends it for these four commands.
Give a new `protect` call before each of these calls that must keep paths.
`signal` compares the protected paths before the host starts and after it exits, except its marker.
So an interrupted run must keep its input, leave an absent output absent, and keep an old output.

To prove that a command never writes through a link, make its output a symbolic link to its input.
Protect both paths, then call `refuses`.
A write through the link changes the input, and a replacement of the link changes the link.

`appears` proves that a run without `--force` never replaces a file that appears during the run.
It refuses `--force` among the arguments.
Its marker and its path must not exist before the call.
It runs the host as `signal` does, and waits up to 10 seconds for a regular marker file.
Then it writes the bytes it chooses to a temporary file beside the path and links that file at the path.
The link fails if the path already exists. The host sees all the bytes as soon as the path appears.
So the host must wait for the path after it writes the marker, for example in a stub of the wrapped program.
After the path appears, the host has 10 seconds to exit, and `runner.DrainLimit` to close its streams.
The host must fail with a valid answer, and its exit must not be 0.
The path must stay the same regular file, with the same bytes and permissions.
So a run that renames over the file, writes through it, or puts a link in its place fails.
The protected paths must stay unchanged, except the marker and the path.

These calls prove the invariants of a command that replaces a user file:

- The input stays unchanged: `protect` the input before `refuses`, `signal`, and `appears`.
- A failure leaves no partial output and keeps the old output: `protect` the output path or its folder before `refuses` and `signal`.
- The command never writes through a link: `refuses`, with the output as a symbolic link to the input.
- Without `--force`, the command never replaces a file that appears during the run: `appears`.

`predicts` proves a mode of a command that [Publication declaration](publication.md) declares in `## Publication`.
`--force` among the arguments selects the mode `replace`, and its absence the mode `create`.
It requires a command with a dry run and arguments without dry-run flags, as `refuses` does.
Both calls receive the same stdin bytes.

1. The dry run must succeed. Its answer gives a path at the key Destination, and a boolean at the key Overwrite.
2. With the treatment `pending`, `pending_checks` lists `publication.<operation>` for each operation of the row.
3. The dry run must change no file of the scenario folder, except the cache and temporary folders of the scratch run. It must keep each protected path too.
4. In the mode `create`, the destination must not exist, because a run without `--force` refuses an existing file.
5. The overwrite choice must say whether the destination exists before the run.
6. The run must succeed, and give the same destination. A regular file must be there after it.
7. The run must keep each protected path, and the destination is never one of them.

The protected paths are the values of the arguments and flags that Protected names, in this call.
A run that fails after a successful dry run fails `predicts`, as on the destination with no hard link of #425.
Each passing call proves the obligation `predicts` of its row, and each passing `appears` call the obligation `appears` of the row `create`.
[Publication helpers](publication-helpers.md) says what `keeps`, `holds`, and `without` check, and how `without` proves the obligation of an operation.
