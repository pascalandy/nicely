---
name: trashcli
description: Move a local file, folder, or link to the trash or recycle bin instead of deleting it for good, so the user can still get it back.
---

# trashcli

Use `ncly trashcli put` when the user wants a file or a folder gone but recoverable. It needs trash-cli 0.24.5.26 or newer (`ncly doctor trashcli`), and no account, key, or payment. Run `ncly describe trashcli put --json` for exact flags, result schemas, and declared error codes.

## Before you move

- Run it with `--dry-run` first. Then add `--force` once the user agrees to remove that exact path
- One call moves one path. Repeat the call for each path
- A link moves as the link. Its target stays
- Add `--ignore-missing` when a missing path is fine. The answer then has `trashed` false

## Know where it goes

- A file goes to the home trash, or to a trash folder at the top of its own volume. `trashed_path` names the place, and `record_path` names the record with the original path
- After `TRASHCLI_NO_TRASH_FOLDER`, ask the user before you add `--home-fallback`. It copies the file to the home trash, which can take time and space. It never copies a folder
- On macOS, the home trash is `~/.local/share/Trash`. Finder does not show it
- This provider cannot list, restore, or empty the trash. The user runs `trash-list`, `trash-restore`, `trash-empty`, or `trash-rm`. Never empty the trash on your own

## After a failure

- `TRASHCLI_PERMISSION_DENIED` and `TRASHCLI_PROTECTED_PATH` come before any effect. Never work around them with `rm`
- After `RUNTIME`, check that the file is still in its place before you repeat the call. A copy without a record can stay in the `files` folder of the trash
- A call stops after 30 seconds, because trash-put never ends on a full disk. `--home-fallback` gets more time for a large file
