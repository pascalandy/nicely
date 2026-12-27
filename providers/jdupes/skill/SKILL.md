---
name: jdupes
description: Find duplicate and unique files, measure redundant bytes, share extents, link or split copies, and manage hash databases.
---

# jdupes

Use jdupes 1.31.3 or newer locally without payment, a key or an account.
Scan one or several folders. Add `--recursive` for subfolders.
Scans skip empty files and symlinks. Multiple names for one inode count as one file.
Paths prefixed with `base64:` encode the original path bytes, including names that cannot be represented in UTF-8.

- Use `ncly jdupes find` for groups of identical files
- Use `ncly jdupes summary` for totals or `ncly jdupes report` for groups and totals
- Use `ncly jdupes check` for a yes or no and `ncly jdupes unique` for files without a match
- Use `ncly jdupes dedupe` to share extents on supported filesystems such as Btrfs, XFS with reflinks, or APFS
- Use `ncly jdupes hardlink` to share one inode, mode and future edits. Check owners, groups and permissions first. Replacing a private copy can grant access to more users. The command refuses to replace files with multiple names, even outside the scan
- Use `ncly jdupes split` to turn hard links in the scan into independent copies. Copies retain current permissions and modification times. Earlier metadata cannot be recovered

Use `--min-size` in bytes, `--extension` with comma-separated extensions, or `--one-file-system` to limit matching.
Redundant bytes do not predict physical savings.
Dry-run writes before using `--force`. Keep folders stable. An interrupted batch may have changed some files already.

## Databases

- Use `ncly jdupes index` to hash nonempty files and `ncly jdupes clean` to refresh an existing database into a separate file
- Use `ncly jdupes backup` to refresh the output and save the previous bytes at the output path plus `.bak`
- Use `--also` for additional folders on these three commands. Repeated folders count once under their first spelling. Use `--database` on read commands to scan with a private copy

Keep outputs outside every scan folder. Repeat the same folder spellings and recursion setting.
The backup can remain if publication of the refreshed output fails.
The database format and extent diagnostics require single-line names.
