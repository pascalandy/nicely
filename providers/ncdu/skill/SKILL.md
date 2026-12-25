---
name: ncdu
description: Save the disk usage of a folder in a file to read, compare, or share later, and check, sum up, or compress such an ncdu export.
---

# ncdu

`ncdu` 2.9.2 or newer is required. It needs no account, key, or payment.
This provider writes only the output file. It never opens the browser of `ncdu`, and it deletes nothing else.

- Use `ncly ncdu export` to keep a record of what fills a folder, such as before a cleanup. Read the file later without a new scan
- Use `ncly ncdu convert` to check an export that someone sent, to get its totals, or to change between plain and compressed JSON. Its dry run gives the totals and writes nothing
- To see the largest files or folders now, without a file, use `ncly dust`

A human opens an export with `ncdu -f <file>`. The output is JSON, so `ncly jq` reads a plain one.

Read `complete` before you trust a total. When it is false, `read_errors` counts what `ncdu` could not read, and the real total can be larger.
Read `other_filesystems` too. A scan never enters another filesystem, such as an external disk, a network folder, or a Btrfs subvolume. Export such a folder on its own.

`disk_bytes` is the space in use, with folders. `file_bytes` is the length of the files. Both count a hard linked file once.

An export holds the full path of the folder and every file name. Ask before you share it.
`convert` drops owners and dates unless you add `--extended`, and `details_dropped` says so. It also replaces the scan time in the file with its own time.
A binary export, which `ncdu -O` writes, is refused.
