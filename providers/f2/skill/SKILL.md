---
name: f2
description: Preview and undo batch renames, rename paired photos or folders, apply CSV mappings, resolve name conflicts and move files or empty directories.
---

# F2

Use f2 2.3.1 locally without an account, key, payment or network.
Work from a trusted, idle directory. Use clean relative paths with no symlinks or parent steps. Keep source and destination on one filesystem.

- Use `ncly f2 preview` to see file substitutions and `ncly f2 rename` to apply them. Use a RE2 pattern and replacement text with capture references. The search covers one folder and skips hidden names
- Use `ncly f2 directories` for folders, `ncly f2 pair` for matching stems and `ncly f2 resolve` to number conflicts
- Use `ncly f2 move` to put renamed files in an existing folder. Use `ncly f2 clean` to collect empty folders in a separate recovery folder
- Use `ncly f2 csv` for a headerless list of original and destination paths relative to the working directory
- Save the successful JSON result's `changes` array. Use `ncly f2 undo` with that array in a file to reverse the batch. Keep the identity and digest intact. A hand-authored list with only from, to and sha256 checks contents alone and cannot distinguish identical replacements

Preview each write with `--dry-run`. Keep the CSV or undo receipt outside any directory being moved. Case-only renames are refused when both names already resolve to the same file. Existing names, cycles and symbolic links are refused. Hard links keep their inode. No operation overwrites files. If interrupted, inspect every source and destination before retrying. Recovery can fail if another writer changes a name.
