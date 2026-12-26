---
name: rsync
description: Copy or back up a local folder into another, keep dated snapshots of a folder, compare two local files or folders, list a folder, copy one file, or make and apply a batch update with rsync.
---

# rsync

`rsync` 3.5.2 or newer is required. The stock rsync of macOS is too old. Every command is free, local, and needs no account.
No command contacts another machine.
No command deletes or moves a file of yours: a mirror with `--delete` and a move are not offered. Nicely may delete a file only through a trash, which it does not have yet.

- Use `ncly rsync sync` to copy new and changed files of a folder into another. It copies the content of the source, not the folder itself
- Use `ncly rsync snapshot` for dated backups. An unchanged file becomes a hard link to the previous snapshot and takes no space. Make the first one with `sync`
- Use `ncly rsync compare` to check a backup by content. It finds missing, changed, and extraneous files, and changes nothing
- Use `ncly rsync list` to get the size, type, and time of all the content of a folder
- Use `ncly rsync copy` to copy the content of one file to a full file path, and verify the result
- Use `ncly rsync batch create` to record the update of a large file or folder as a small batch
- Use `ncly rsync batch apply` to rebuild the new file or folder elsewhere from that batch and the exact old one. Apply only a batch that you trust

To list what a sync would change, run it with `--dry-run --force`. Without `--force`, a sync that would change an existing entry is refused, also in a dry run.
A sync never replaces a file with a folder, or a folder with a file. It keeps files that only the destination has.
A sync skips a file with the same size and time, and a snapshot links it to the previous one. Add `--checksum` to a sync when only the content can tell, and check a snapshot with `ncly rsync compare`. A forced sync also replaces a newer file of the destination.
A pattern of `--exclude` is an rsync pattern: `node_modules` matches at any depth, and `/build` only at the top.
A sync, a snapshot, or a rebuilt folder keeps links, file times, and the permissions that your umask allows, but no owner or group. A copy keeps the content only, and refuses an empty file.
Never edit a file inside a snapshot, because the other snapshots share it.
A path always names a local file, even with a colon in its name.
An answer lists at most 1,000 rows. Its counts cover all of them.
