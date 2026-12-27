# Publication declaration

Declare each command that creates or replaces a user file in `spec.md`.
It applies [Generic cases](generic-cases.md) to the publication of the output, as COR-104-T6 of [D068](../../explanation/decisions/D068-verification-map.md) decides.
The kit checks declarations and runs.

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
| `rename` | Replaces a file. A create may replace only its own exclusive reservation through `platform.PublishStaged` |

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
The SDK gives the verifier a reader over a private copy.
Allow space for both files during verification. The verifier must consume every byte and check the result against the request.
Validate any remaining bytes after decoding, including permitted whitespace. A signature alone cannot prove valid content.
`FileOutput` renames authorized replacements. New files still require a hard link and fail on exFAT.
A new file takes its permissions from the process umask. Replacement preserves the old file's permission bits.
The SDK rejects a nonregular destination with `fs.ErrInvalid`. A competing create without permission to replace returns `fs.ErrExist`.
With permission, a detected conflict returns `platform.ErrOutputChanged`. Do not request confirmation again.
Use `platform.WatchOutput` before version probes.
`platform.OutputTree` records files before archive probes.
If `platform.HasLinks` is true, call `platform.AfterReplace` for later outputs. Replacing one hard link changes the change time of the others.
Before the rename, the SDK compares the old file with its state at the start of `Publish`: inode, mode, size, modification time, and change time.
A write in place is thus a conflict. So is a `touch`, a new hard link, or a new extended attribute, because the SDK cannot tell them from a write. A read is none.
Another writer can still change that path between the check and rename. A program that keeps the old file open can also write to it later.
Some writes can stay invisible to the check: through a memory map, or from another machine on a network file system.
So can a write of the same size where the file system has coarse times or no change time, such as FAT.
Before publication, failure leaves the destination untouched. The SDK removes its stage.

## Existing stages

Use `platform.PublishStaged` for verified files in private stages.
The caller owns consent and stage cleanup.
Record destinations with `platform.PrepareOutputs` before any child starts, including version probes.
Pass the resulting context to `PublishStaged`.
Find names chosen by a tool with `OutputListing.Find`. It also matches names in another case.
In each `StagedFile`, set `Stage` to the private file and `Path` to its destination.
Set `Before` to the original file information, or nil for an absent destination even with `--force`.
For new files, backups and restores, try exclusive rename, then a hard link.
If neither operation is supported, reserve the name with `O_CREATE|O_EXCL`.
Replace or clean up only an unchanged empty reservation. An earlier creator wins.
A kill can leave an empty file. A writer can intervene after the final check before rename or cleanup.
On macOS exFAT, another empty file can have the same inode number and metadata as the reservation.
The scenario guard cannot identify reservations. It rejects a bare `rename` declaration for creation.
Only `platform.PublishStaged` may use this fallback, which the SDK tests directly.
A replacement requires the same file and unchanged metadata including change time.
Refresh hard links immediately after moving an original.
An edit preserving size and modification time between that move and the refresh can escape detection.

Publish a primary file and its report or first pass together.
Include stale files with `Remove`. Remove a stale symbolic link by its directory entry, leaving its target alone.
Reject duplicate destinations and recheck that requested paths still resolve to their prepared destinations.
Check every file before moving any, then recheck each replacement before moving its original.
Check cancellation before the first move. Once started, finish the set or roll it back.
Backups stay beside the destination and include its filename, shortened if necessary.
Rollback leaves later edits alone. If restoration fails, the error names the backups.
`provider.PublicationFailure` preserves the provider's conflict code and reports recovery errors as `RUNTIME`.
`provider.PublicationWarnings` reports leftover stages and backups after success with the provider's `_CLEANUP_FAILED` warning.
Generated attachments must preserve replacement permissions and never replace their source media.
For generated names, `ReplaceLink` replaces a matching symbolic link entry and keeps its target, even an input.
Before installing a whole directory, call `platform.CheckPreparedOutputs` to check the requested path and cancellation.
A new directory may have a trailing slash.
`FileOutput.PublishContext` covers probes and cancellation.
