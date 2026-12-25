---
name: dust
description: Find what takes the disk space of a folder, its largest files, its size by file type, its file counts, or its most recent change.
---

# dust

`dust` 1.2.8 or newer is required. It needs no account, key, or payment.
Each command only reads. It measures the current folder when no path is given. It ignores the `dust` config file of the user.

- Use `ncly dust measure` to see where the space of a folder goes, as a tree with the largest entries first
- Use `ncly dust files` to find the largest files, and `ncly dust folders` for the largest folders
- Use `ncly dust types` to compare file extensions
- Use `ncly dust count` when a disk runs out of inodes, or to find the folder with the most files
- Use `ncly dust times` to find the folder that changed or was read last

Sizes are the disk space in use. Add `--apparent-size` to compare with the length of a file or of a download. That flag also counts each hard link again.

Read `complete` before you trust a total. When it is false, `problems` names what `dust` could not read, and the real total can be larger.
Read `limit_reached` before you say that nothing else is large. The total still counts the entries that the limit leaves out.
`dust` reads a date before 1970 as the same distance after 1970.

A value of `--ignore-directory` or `--collapse` that is not under the measured path changes nothing, without a message.

This provider deletes nothing. To find files by name or age without a size, use `ncly fd`.
