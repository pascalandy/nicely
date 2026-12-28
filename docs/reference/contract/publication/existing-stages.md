# Existing stages

Use `platform.PublishStaged` for verified files in private stages.
The caller owns consent and stage cleanup.
Record destinations with `platform.PrepareOutputs` before any child starts, including version probes.
Pass the resulting context to `PublishStaged`.
`OutputListing.Find` checks file and parent identity.
Dry runs can miss Unicode normalization aliases.
In each `StagedFile`, set `Stage` to the private file and `Path` to its destination.
Set `Before` to the original file information, or nil for an absent destination even with `--force`.
For new files, backups and restores, try exclusive rename, then a hard link.
If neither operation is supported, reserve the name with `O_CREATE|O_EXCL`.
Replace or clean up only an unchanged empty reservation. An earlier creator wins.
A kill, or a failed check or cleanup, can leave an empty file. A writer can intervene after the final check before rename or cleanup.
On macOS exFAT, another empty file can have the same inode number and metadata as the reservation.
The scenario guard cannot identify reservations. It rejects a bare `rename` declaration for creation.
Only `platform.PublishStaged` and `platform.FileOutput` may use this fallback, which the SDK tests directly.
List a stage with `platform.StageEntries`. It leaves out the `._name` files that macOS adds on a volume other than APFS or HFS+, such as exFAT.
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
Check input identity and consent for every generated file, including alternate spellings.
`ReplaceLink` replaces a generated link entry, preserving its regular target and permissions.
Before installing a whole directory, call `platform.CheckPreparedOutputs` to check the requested path and cancellation.
A new directory may have a trailing slash.
`FileOutput.PublishContext` covers probes and cancellation.
