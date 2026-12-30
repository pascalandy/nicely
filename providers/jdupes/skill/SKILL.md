---
name: jdupes
description: Find duplicate and unique files, measure redundant bytes, share extents, link or split copies, and manage hash databases.
---

# jdupes

Use `jdupes` 1.31.3 or newer locally without payment, a key, or an account.
Run `ncly describe jdupes find --json` (or any other runnable `ncly jdupes` command) for flags, bounds, and result schemas.
Scans skip empty files and symlinks. Multiple names for one inode count as one file, except in `ncly jdupes split`.
Paths prefixed with `base64:` encode the original path bytes, including names that are not valid UTF-8 or already start with `base64:`.

- Use `ncly jdupes find` for groups of identical files
- Use `ncly jdupes summary` for totals or `ncly jdupes report` for groups and totals
- Use `ncly jdupes check` for a yes or no and `ncly jdupes unique` for files without a match
- Use `ncly jdupes dedupe` to share extents on supported filesystems such as Btrfs, XFS with reflinks, or APFS
- Use `ncly jdupes hardlink` to replace duplicate copies with hard links sharing one inode, mode, and future edits. Check owners, groups, and permissions first, because replacing a private copy can widen access. The command refuses to replace copies that already have multiple hard links (even outside the scan) and refuses cross-device matches
- Use `ncly jdupes split` to turn hard links in the scan into independent copies. Copies retain current permissions and modification times; earlier metadata cannot be recovered

Redundant bytes do not predict physical savings.
Dry-run writes before passing `--force`. `dedupe`, `hardlink`, and `split` require `--force` or interactive confirmation even when zero changes are planned. Keep folders stable while running; an interrupted batch may have changed some files already.

## Databases

- Use `ncly jdupes index` to build a full hash database of nonempty files
- Use `ncly jdupes clean` to refresh an existing database into a separate file while discarding stale entries
- Use `ncly jdupes backup` to refresh the output and save the previous bytes beside it with a `.bak` suffix

Keep database outputs outside every scan folder and refuse overwrites without `--force` or interactive confirmation. Repeated scan folders count once under their first spelling. Repeat the same folder spellings and recursion setting when reusing a database.
The backup can remain if publication of the refreshed output fails.
The database format and extent diagnostics require single-line file names.
