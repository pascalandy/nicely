---
name: duf
description: Show how full disks and other mounted filesystems are, find the filesystem of a folder, check inodes, and list mounts with their options.
---

# duf

`duf` 0.9.1 or newer is required. It needs no account, key, or payment, and it changes nothing.

- Use `ncly duf list` to see how much space is used and available. Pass a file or folder to ask about its filesystem only
- Use `ncly duf inodes` when a disk refuses new files although it has space. Some filesystems, such as btrfs, count no inodes, and `without_inodes` counts them
- Use `ncly duf mounts` for every mount with its options, such as `ro`, and its raw blocks

Without a path, `list` and `inodes` hide some filesystems, such as proc and overlay mounts. Add `--all` to include them.
On Linux, the group `binds` is always empty, because `duf` marks no bind mount there.
Several mounts can share one disk, so never add their sizes.
When two filesystems share one mount point, `list` and `inodes` give the one in use. `mounts` gives both, each with the numbers of the one in use.
Read `truncated` and `unreadable` before you trust an answer as complete. They report filesystems over `--max-results`, and mounts that `duf` could not read.

To find which folders or files take the space, use another tool.
