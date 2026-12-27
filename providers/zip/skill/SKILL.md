---
name: zip
description: Create, update, inspect, test or extract unencrypted ZIP archives with Info-ZIP.
---

# ZIP archives

Use Zip 3.0 and UnZip 6.00. Traditional ZIP encryption is weak. These commands reject encrypted members and never take passwords or remove source files.

- Run `ncly zip list a.zip` for names and `ncly zip test a.zip` for a data check. Use `ncly zip check a.zip` to run Zip's own test with UnZip
- Use `ncly zip entry a.zip notes.txt --json` to read one literal member as base64 (up to 1 MB)
- Preview `ncly zip create out.zip notes --dry-run` to pack a relative file or directory recursively
- Preview `ncly zip change a.zip out.zip notes --dry-run` to add or replace files, or `ncly zip remove a.zip out.zip notes.txt --dry-run` to omit one file. Keep at least one member and use a distinct output
- Preview `ncly zip extract a.zip out --dry-run` to unpack into a new folder. Only the owner gets access. Existing destinations are refused
- Remove `--dry-run` to write. Confirm archive replacement or pass `--force` only for an intended overwrite. Use ordinary files and directories without links, wildcards or parent traversal
