---
name: tar
description: Create a tar archive from files and folders, list what a .tar file holds, extract all of it or one file, add, update, or delete entries, join two archives, and compare an archive with a folder.
---

# tar

GNU tar 1.35 or newer is required. It is free and needs no account. The tar of macOS is another program and is refused.

## Choose a command

- Use `ncly tar list` before anything else on an archive that you did not make
- Use `ncly tar create` to store files and folders. Go to the parent folder first, because the stored names follow the paths that you give
- Use `ncly tar extract` for the whole archive, and `ncly tar extract-file` for the content of one stored file
- Use `ncly tar append` to add files, and `ncly tar update` to add only files that are newer than their stored copy
- Use `ncly tar delete` to leave out members, and `ncly tar concatenate` to join two archives
- Use `ncly tar compare` to check a backup against a folder

## Know the limits

- Only plain archives work. For `.tar.gz`, `.tar.xz`, or `.tar.zst`, decompress first with the provider `gzip`, `xz`, or `zstd`, and compress last
- `append`, `update`, and `delete` write a changed copy. To change the archive itself, give its path as the output with `--force`
- `extract` never replaces an entry. It refuses an archive whose members or links could reach outside the folder
- Sockets, FIFOs, and devices are refused

## Read the answer

- An archive can hold several copies of one name. The last copy is the current one, and `extract` and `extract-file` use it
- In `compare`, `same_content` ignores differences of time, mode, and owner alone. A file that exists only in the folder is not reported
- `modified` is in UTC. The formats `gnu` and `ustar` store whole seconds
