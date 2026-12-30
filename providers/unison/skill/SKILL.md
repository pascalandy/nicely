---
name: unison
description: Synchronize two local folders in both directions, skip conflicts, choose the winning side, or sync one relative path.
---

# Unison

Unison 2.54.0 runs locally for free without an account.

- Use `ncly unison sync` for two-way updates. Inspect `items` for skipped changes, including conflicts.
- Use `ncly unison prefer` only when the left or right folder should win every conflict.
- Use `ncly unison path` to limit updates to one relative file or subtree.

Run `ncly describe unison sync --json`, `ncly describe unison prefer --json`, or `ncly describe unison path --json` for flags and result schemas.
Start with a dry run. It checks the inputs, but only a real run compares content.
Both folders can change. Confirm only after reviewing them. Deletions are disabled on both sides.
Unison checks file contents even when size and modification time match. It does not synchronize permission bits.
Unison keeps synchronization history in `~/.ncly-unison`. A transfer failure can leave partial changes. Inspect both folders before retrying.
