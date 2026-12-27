# Publication declaration

This part says how `spec.md` declares each command that creates or replaces a user file, and what the test kit requires of it.
It applies [Generic cases](generic-cases.md) to the publication of the output, as COR-104-T6 of [D068](../../explanation/decisions/D068-verification-map.md) decides.
The provider keeps its publication code. The kit checks the declaration and the runs.

## The form

`spec.md` holds a part `## Publication`. Its first table has one row for each mode of each command that creates or replaces a user file:

| Command | Mode | Destination | Overwrite | Protected | Operation | Dry run |
|---|---|---|---|---|---|---|
| `ncly notes export` | create | `output` | `overwrite` | `file` | `link` | checks |
| `ncly notes export` | replace | `output` | `overwrite` | `file` | `rename` | checks |

- **Command**: a running command of the manifest, in backticks. It declares a dry run, because every command that writes accepts `--dry-run`
- **Mode**: `create` for a run without `--force`, or `replace` for a run with it. A command with `replace` declares the switch `force`
- **Destination**: the key that holds the path of the published file, in the dry-run answer and in the answer of the run. Both schemas of the manifest declare it
- **Overwrite**: the boolean key of the dry-run answer that says whether the run replaces a file. The dry-run schema declares it
- **Protected**: the arguments, such as `file`, and the flags with one value, such as `--input`, whose paths the run keeps unchanged. Write `None` when no path is protected
- **Operation**: each operation that publishes the file in this mode. Each operation is also an ability that the file system of the destination needs
- **Dry run**: `checks` when the dry run checks each operation as the run does, and refuses as the run refuses. `pending` when the dry run cannot check them, so it predicts no success

These are the operations:

| Operation | What it does |
|---|---|
| `link` | Makes a hard link, which fails on an existing file |
| `rename-noreplace` | Renames, and refuses to replace a file, such as `renameat2` with `RENAME_NOREPLACE` on Linux, or `renamex_np` with `RENAME_EXCL` on macOS |
| `rename` | Renames, and replaces a file. The mode `create` cannot use it, because Generic cases forbid a check and then a rename that replaces |

With `pending`, the dry-run answer lists `publication.<operation>` in `pending_checks` for each operation, such as `publication.link`.
An item is that string, or an object whose `id` is that string.

A command may write a user file when its `effects` set `user_writes`, or when it declares no `effects`, as [Manifest](manifest.md) says.
Such a command runs the mode `create`.
It also runs the mode `replace` when it declares the switch `force`.
Each mode that it runs has a row, or a reason for the obligation `publication`.
A row of a command whose declared `effects` do not set `user_writes` fails.
When no command creates or replaces a user file, the part says `None`.

## Obligations

Each row gives obligations. A scenario proves each one with a check of the kit, or the second table gives its reason:

| Obligation | Of | The check that proves it |
|---|---|---|
| `predicts` | Each row | A `predicts` call of the command in that mode passes |
| `appears` | A row `create` | An `appears` call of the command passes |
| Each operation, such as `link` | Each row | A `refuses`, `predicts`, or `keeps` call of that mode passes after `without` and that operation, on Linux, as [Publication helpers](publication-helpers.md) says |
| `publication` | A mode with no row | None: the mode writes no user file, though the `effects` of its command allow it |

The second table has the columns Command, Mode, Obligation, and Reason:

| Command | Mode | Obligation | Reason |
|---|---|---|---|
| `ncly notes export` | create | `link` | Its publication starts after a paid step, which no scenario runs. The source review checks that the run fails closed without a hard link |

The Mode of the obligation `publication` is the mode with no row, or `-` for a command with no row.
Each reason names an obligation of its row, and says why no scenario proves it and what proves it instead.
The reviewer of round 1 accepts each reason, as for an `untested` code.

## What the kit checks

Before the scenarios, the kit checks the form against the manifest, as [Test kit](test-kit.md#what-it-checks) lists.
After all scenarios finish, it reports each obligation without a passing check and without a reason.
It also reports a reason for an obligation that a check proved, so that no reason stays after its check.
On a platform other than Linux, it skips the obligations of the operations, and prints a notice that names the platform.
`just scenario` skips this report, as it skips coverage.
[Scenario commands](scenario-commands.md) says what `predicts` checks.

## One local file

For a single output, the client can use [platform.FileOutput](../../../sdk/platform/output.go).
Shared input helpers live in [paths.go](../../../sdk/platform/paths.go).
`CheckRegularInput` verifies a regular file without blocking on FIFOs.
`CheckDistinctPaths` rejects path aliases with `ErrSamePath`, and `FileArg` guards leading dashes.
Pass the selected path unchanged. Only set `Replace` after explicit authorization and the provider's input and alias checks.
`Check` inspects the destination without writing. It cannot promise that a later link or rename will succeed.
`Publish` supplies an unused name inside a private sibling directory to the producer.
The producer must finish all writes before returning. A missing, empty or nonregular result fails.
The SDK copies the bytes privately and passes a reader over that copy to the provider's verifier.
Allow space for both files during verification. The verifier must consume every byte and check the result against the request.
Validate any remaining bytes after decoding, including permitted whitespace. A signature alone cannot prove valid content.
On success the SDK links the copy into place without replacement, or renames it for an authorized replacement.
A new file takes its permissions from the process umask. Replacement preserves the old file's permission bits.
The SDK rejects a nonregular destination with `fs.ErrInvalid`. A competing create without permission to replace returns `fs.ErrExist`.
With permission, a detected conflict returns `platform.ErrOutputChanged`. Do not request confirmation again.
Use `platform.Unchanged` on file information from before and after processing to extend the same comparison to work before `Publish`.
When a command replaces several files, call `platform.AfterReplace` for each later file. Two outputs can be hard links to one file, and replacing the first changes the change time of the second.
Before the rename, the SDK compares the old file with its state at the start of `Publish`: inode, mode, size, modification time, and change time.
A write in place is thus a conflict. So is a `touch`, a new hard link, or a new extended attribute, because the SDK cannot tell them from a write. A read is none.
Another writer can still change that path between the check and rename. A program that keeps the old file open can also write to it later.
Some writes can stay invisible to the check: through a memory map, or from another machine on a network file system.
So can a write of the same size where the file system has coarse times or no change time, such as FAT.
A failure before publication leaves the destination untouched. The SDK removes its own staging directory.

## Existing stages

Use `platform.PublishStaged` when the program already produced and verified a staged file.
Set `StagedFile.Before` before the first tool call that can change the destination.
Pass nil when the destination was absent, even with `--force`.
A new file uses an exclusive rename, with a hard link as fallback when the filesystem lacks that operation.
A replacement requires the same file and unchanged metadata including change time.
The caller owns staging cleanup and overwrite consent.
A comparison cannot protect against a writer between the last check and rename.
Each `StagedFile` names the private file in `Stage` and the destination in `Path`.
For a group, the SDK checks every file first, then checks each replacement again immediately before moving the original.
On failure it tries to roll back earlier moves, leaving any newer edits alone.
When neither operation works, the command fails without overwriting an existing file.
Backups stay beside the destination, outside the private staging folder.
If rollback cannot restore a backup, the error names the saved file so the user can recover it.
`provider.PublicationFailure` gives a specific message and hint for an output conflict or incomplete recovery.
It preserves the provider's error code for a conflict. Recovery errors use `RUNTIME`.
Record the destinations before starting any child, including a version probe.
Check cancellation immediately before the first move. Once a set starts moving, finish it or roll it back even after cancellation.
Include the original filename in each backup name so that users can identify it after a crash.
Refresh hard links immediately after moving an original.
An edit preserving size and modification time between that move and the refresh can escape detection.
Use `platform.PrepareOutputs` to pass the initial file list or directory contents through the request context to `PublishStaged`.
A stale file marked `Remove` joins the same rollback set as the new files.
Use `provider.PublicationWarnings` to report leftover stages and backups with the provider's `_CLEANUP_FAILED` warning after success.
