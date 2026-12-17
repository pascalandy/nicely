# Distillation live plan

What can an author prove with `just distill live`, and how?
The author writes `live.json` in the workspace. The runner decides what earns a [receipt](distillation-verdict.md#live-evidence).

## Plan

`live.json` follows the [plan types](../../../tools/cmd/distill/live/types.go).
The [qpdf proof](../../../tools/cmd/distill/live/qpdf_test.go) builds a full plan.

| Field | Content |
|---|---|
| `Build` | `Revision` is the commit of the clean checkout. `Package` is `./providers/<tool>/cmd/ncly-<tool>`. `Name` is `ncly-<tool>` |
| `Program` | The absolute path of the upstream program |
| `Fixtures` | Input files by plain name, with their bytes in base64 |
| `Cases` | Named groups of assertions. Each assertion gives its job, its ID, its arguments and its expected outcome |

Each approved assertion ID of each selected job needs one assertion.
A plan cannot add an ID to the approved scope.

## What the runner accepts

- The system installed the program as `<executable>` in `/usr/bin`, `/usr/local/bin` or `/opt/homebrew/bin`
- The pinned manifest declares the program. Its version probe prints the version of the approved inventory
- The arguments start with a command that the manifest declares and runs. They end with `--json`
- The command declares its effects, with no network use, no billing and no key
- No argument is an absolute path, starts with `~` or holds `..`

A provider that needs two programs, a key or the network has no live proof yet. Report that as a blocker.

## Folder of an assertion

Each assertion runs in a new folder that holds a fresh copy of every fixture.
A file from one assertion never reaches the next one.
To prove a refusal on an occupied output, supply that output as a fixture.

## Expected outcome

| Part | Rule |
|---|---|
| Success | `Exit` is 0 with no `Code`. Name at least one field or one file |
| Refusal | `Exit` is not 0. `Code` is the single error code. Name no field |
| `Fields` | Top-level numeric or boolean keys of the answer. Envelope keys and text earn no credit |
| `Files` | Files of the folder by plain name, each with `Exists`, `Prefix` and `Same` |

`Prefix` holds the first bytes of the file in lowercase hexadecimal, at most 32 bytes.
`Same` is true when the file still holds the bytes of the fixture with its name.
A successful command that declares `user_writes` needs an expected file. Its dry run does too.
For a dry run, expect the output with `Exists` false.

After the command, the runner checks the folder:

- Each entry is a regular file. It is a fixture or an expected file
- A fixture that `Files` does not name keeps its bytes

For example, a conversion expects its output with `Exists` true and the first bytes of the format in `Prefix`.
Its refusal on an occupied output expects that fixture with `Same` true.

## Limits of the proof

The runner proves that a declared command ran with the trusted program on its path and gave the expected outcome.
It cannot prove that this outcome shows the job.
The [independent reviewer](distillation-verdict.md#review-events) reads `live.json` and checks each assertion against its job.
