---
name: xorriso
description: Create an ISO image from a folder, make it bootable, list or extract what an .iso file holds, add, replace, move, or delete its files, change its volume name or attributes, check it for damage, compare it with a folder, and manage its sessions and partitions, all on image files.
---

# xorriso

GNU xorriso 1.5.8 or newer is required. It is free, needs no account, and needs no root. Every command works on image files. A disc drive or any path below `/dev` is refused.

## Choose a command

- Look first: `ncly xorriso info` for the volume and its sessions, `ncly xorriso list` for the files, and `ncly xorriso boot-records` and `ncly xorriso system-area` for the boot data
- New image: `ncly xorriso create` keeps owners and permissions. `ncly xorriso mkisofs` gives everything to root, and makes the image bootable for BIOS, EFI, or both
- Take files out: `ncly xorriso extract` for a folder, `extract-file` for one file, and `extract-bytes` for a part of it
- `join` writes several stored parts into one file, and `extract-boot` writes the boot images
- Change the content: `add`, `add-bytes`, `update`, `remove`, `move`, `clone`, `mkdir`, `link`, `hide`, and `filter`
- Change the names and rights: `label` for the volume, and `set` for one entry. Read them back with `attributes`
- Change the boot data: `set-boot`, `remove-boot`, and `append-partition`
- Keep the history: `append-session` adds files behind the old session, and `revert-session` goes back to it
- Find damage: `check` reads every block, `verify-files` compares the recorded checksums, and `compare` checks an image against local files
- `ncly xorriso mount-command` only prints a command. A person decides whether to run it as root

## Know the limits

- A changing command writes a copy. To change the image itself, give its path as the output with `--force`
- `update` also deletes entries that the local folder no longer holds
- A copy keeps the boot images and the partition table, or the command is refused with `XORRISO_BOOT_LAYOUT_LOST`. For such a hybrid image, use `append-session`
- `extract` never replaces a file, and refuses links that point outside the folder
- `hide` keeps the content in the image, so it protects nothing. The next change drops the hidden content
- ACLs and extended attributes of local files are not stored. Add them with `set`
- Files that `filter --with zisofs` compressed come out in their original form, and a later change of the image stores them decompressed

## Read the answer

- `check` and `verify-files` succeed on a damaged image. Read `healthy` or `matches`
- `verify-files` needs recorded checksums. Images from these commands have them, and most others give `recorded: false`
- In `compare`, `same_content` ignores differences of time, mode, and owner. The time of the last status change is never reported
- Every other command refuses to copy or extract damaged content when the image records its checksums. Without them, only a cut is found
- A volume name can come back in capital letters with underscores
