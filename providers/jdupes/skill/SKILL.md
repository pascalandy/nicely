---
name: jdupes
description: Find duplicate or unique files, count redundant bytes, share identical extents on Linux, and build or refresh a hash database.
---

# jdupes

Use jdupes 1.31.3 or newer locally without payment, an account or a key.
Scans compare regular files in one folder and skip empty files, symlinks and repeated hard links.
Only find offers recursion.

- Use `ncly jdupes find` for groups of identical files
- Use `ncly jdupes summary` for totals or `ncly jdupes report` for both groups and totals
- Use `ncly jdupes check` for a yes or no and `ncly jdupes unique` for files without a match
- Use `ncly jdupes dedupe` on Linux to ask the filesystem to share identical extents while keeping separate files
- Use `ncly jdupes index` to populate a full database and `ncly jdupes clean` to refresh it into a separate file
- Use `ncly jdupes backup` to save the old database when a private refresh rewrites it

Redundant bytes count extra copies. They do not predict physical savings.
Keep the folder stable during a scan. A failed extent request may have shared some data already.
Dry-run writes first. Use separate database paths outside the folder and the same folder spelling for each refresh.
The experimental database needs nonempty files with single-line names. Backup needs a change that triggers a rewrite.
