# Distillation live plan

What can an author prove with `just distill verify`, and how?
The author writes a plan. The runner decides what earns a [receipt](distillation-verdict/live-evidence.md).

## Plan

The plan has two files, and both follow the [plan types](../../../tools/cmd/distill/live/types.go).

| File | Fields | Content |
|---|---|---|
| `live.json` in the workspace | `Build`, `Program`, `Programs`, `ModelFiles` | The run settings |
| `providers/<tool>/live.json` in the candidate | `Fixtures`, `Models`, `Limits`, `Settings`, `Cases` | What each assertion proves |

`Build` gives the `Revision` of the clean checkout, the `Package` `./providers/<tool>/cmd/ncly-<tool>` and the `Name` `ncly-<tool>`.
`Program` is the absolute path of the upstream program.
`Programs` maps each second program of the [inventory](distillation-records.md#inventory) to its absolute path.
`Fixtures` holds small input files by name, with their bytes in base64.
A name can start with one dot or one underscore, such as `.ignore`. It can be in folders, such as `notes/a.md`.
It can hold spaces and parentheses, such as `Alien (1979).mkv`, but no space at either end, no accent and no control character.
A name that ends with a slash, such as `inbox/`, is an empty folder with no bytes.
`Models` maps the name of a large input, such as `models/tiny.bin`, to its SHA-256. `ModelFiles` maps that name to the absolute path of the file.
A model is a regular file that is not executable. Each command reads it in its folder, and cannot change it.
`Limits` can hold `AssertionSeconds`, 30 by default and 300 at most, and `RunSeconds`, 120 by default and 1,800 at most.
`Settings` can name `/etc/java-openjdk`, which Java reads. The command sees that folder read-only, and nothing else of `/etc` but its account.
The folder holds only plain files that root owns. The receipt keeps the SHA-256 of its whole tree, so other settings need a fresh run.
`Cases` holds named groups of assertions. Each assertion gives its job, its ID, its arguments and its expected outcome.

The runner reads the cases, fixtures, models, settings and limits from the tested revision, never from the workspace or the working tree.
Any changed assertion requires a new commit and a fresh `just distill verify` run.
The [qpdf plan](../../../providers/qpdf/live.json) is a full example.

Each approved assertion ID of each selected job needs one assertion.
A plan can add assertions to a selected job, each with its own ID, to prove a refusal or a dry run.
An added assertion must pass like the others. The runner ignores an assertion of a job outside the selection.

## What the runner accepts

- The system installed the program as `<executable>` in `/usr/bin`, `/usr/local/bin` or `/usr/bin/vendor_perl`, and it resolves inside `/usr`
- The name of the program has lowercase letters and digits. One `.`, `_` or `-` can join two parts, as in `todo.sh`
- The pinned manifest declares the program. Its probe is `--version`, `-version`, `-V`, `-v`, `-ver` or `version`. Only `7z`, which refuses all six, may use `i`
- The first word of the probe output that starts with numbers joined by a dot equals the approved version. A `v`, a `V`, or the program name and a hyphen may come before the numbers, as in `jq-1.8.2`. For the programs of FFmpeg, an `n` may come before the numbers, as in `n9.1`. One final dot is no part of the version. In a line such as `Ispell Version 3.2.06 (but really Hunspell 1.7.6)`, only the text after `but really` and the name of the program counts
- The arguments start with a command that the manifest declares and runs. They end with `--json`
- For a command job, that command is the one that its row names in the pinned `progress.toml`
- The command declares its effects, with no network use, no billing and no key
- No argument is an absolute path, starts with `~` or has a `..` path element

Each second program passes the same checks as the first one. The receipt names its version and its SHA-256.
The report lists in `Undeclared` each program that the manifest declares and the inventory does not name.
The provider does not find it on its `PATH`, but could find it beside another program.

A provider that needs a key, the network or a system file other than `/etc/passwd` and those settings has no live proof yet.
Report that as a blocker.

## Folder of an assertion

Each assertion runs in a new folder that holds a fresh copy of every fixture.
A file from one assertion never reaches the next one.
To prove a refusal on an occupied output, supply that output as a fixture.

The runner confines the provider with bubblewrap, so a live proof needs Linux.
The version probe runs in the same sandbox, in the empty target. Its `PATH` is `/usr/bin`, because a program can be a script.
The provider gets no network. It reads `/usr`, its own files and the program.
Its `/etc/passwd` has one fixed line, for the user `nicely` with the ID 1000.
It writes in the folder of the assertion. Its `/tmp` and its home folders start empty and vanish after the command.
The runner never falls back to a command without that sandbox.

## Expected outcome

| Part | Rule |
|---|---|
| Success | `Exit` is 0 with no `Code`. Name at least one field, equal check, or file |
| Report (exit 78) | `Exit` is 78 with no `Code`, for a stdout `report` command. Name a field, equal check, or file |
| Refusal | `Exit` is not 0. `Code` is the single error code. Name no field or equal check |
| `Fields` | Top-level numeric or boolean keys of the answer. Envelope keys and text earn no credit |
| `Equal` | Top-level JSON values on `Assertion`, outside `Outcome`. Keys must not overlap `Fields` or envelope keys |
| `Files` | Files and folders by name, as in `Fixtures`, each with `Exists`, `Prefix`, `Same`, and `SHA256` |

`Prefix` holds the first bytes of the file in lowercase hexadecimal, at most 32 bytes.
`SHA256` holds the 64-character lowercase hexadecimal digest of an existing regular file.
`Same` is true when the file still holds the bytes of the fixture with its name.
A folder has only `Exists`.
A successful command that declares `user_writes` needs an expected file. Its dry run does too.
For a dry run, expect the output with `Exists` false.

After the command, the runner checks the whole tree of the folder and follows no link:

- Each file is a regular file. It is a fixture or an expected file
- Each folder is named, or leads to a fixture or to a file that the plan expects to exist
- A fixture that `Files` does not name keeps its bytes. A folder stays

A dry run that leaves an empty folder fails, unless the plan names that folder.
A tool that gives a new file a random name has no live proof for that job.

For example, a conversion expects its output with `Exists` true and the first bytes of the format in `Prefix`.
Its refusal on an occupied output expects that fixture with `Same` true.

## Runtime checks and receipts

After checking the answer envelope, the harness validates `answer.Line` against the command's compiled `AnswerSchema`.
It parses declared flags, shorthands, and `--` to detect dry-run mode and select `dry_run_schema`.
Successful `text` commands skip JSON checks, reject `Fields` and `Equal`, and still verify files.
Each `Equal` entry compiles as a JSON Schema `const` check against the answer line.
`Equal` schema `const` checks use JSON numeric equality, so `1`, `1.0`, and `1e0` compare equally. `EqualDigest` separately preserves their exact JSON number spelling to avoid float precision loss.
Persisted receipts record only `EqualDigest` and `EqualMatched`, never raw response text or expected values.

Workspace receipts use format version 2, so stale format version 1 receipts fail verification.
Committed `providers/<tool>/live.json` plans remain backward compatible.
Harness failures report the test name, `job/id`, check stage, and diagnostic reason. A Go test run timeout is reported as `run_timeout` with its validated duration and active case when available; private panic and stack output is omitted.
Outcome mismatches name the exact failing exit, code, field, file property, or `Equal` digest.

## Limits of the proof

The runner proves that the command of the job gave the expected outcome, with only the trusted programs on its path.
It does not see which program the provider called. The [review checklist](../../../.agents/skills/distill-a-provider/review.md) checks that the client makes every call.
It cannot prove that an outcome shows its job. The independent reviewer checks each assertion against its job.
