---
name: sevenzip
description: Open, extract, create, change, split, encrypt, and check archives such as 7z, zip, rar, tar, and iso with 7-Zip. Also hash files, and write or verify checksum files.
---

# sevenzip

Use `ncly sevenzip` when a user has an archive or wants one. It needs the program `7z` 26.06 or newer (`ncly doctor sevenzip`), and no account or key.

## Choose a command

- See what is inside: `ncly sevenzip list`. It reads many formats that nothing here can create, such as rar, iso, cab, and rpm. `ncly sevenzip formats` lists them
- Get everything, or some folders: `ncly sevenzip extract`. Get one file at an exact path: `ncly sevenzip entry`
- Make an archive: `ncly sevenzip create`. For a size limit per file, such as an upload limit, use `ncly sevenzip split`. For a Linux user without 7-Zip, use `ncly sevenzip sfx`
- Change an archive: `ncly sevenzip update`, `ncly sevenzip delete`, and `ncly sevenzip rename`. Pass `--output` to keep the original, or `--force` to replace it
- Check an archive: `ncly sevenzip test`. Check downloaded files against a checksum file: `ncly sevenzip verify`
- Hash files: `ncly sevenzip hash` prints the hashes, and `ncly sevenzip checksums` writes a file for `verify`
- Measure this machine: `ncly sevenzip benchmark`

For one gzip, xz, or zstd file, prefer `ncly gzip`, `ncly xz`, or `ncly zstd`.

## Know before a call

- Entry names are exact. No command expands a wildcard. Copy a path from `list`
- `extract` replaces no file, and `split` replaces no volume. Choose another folder or name when they refuse
- A `.tar.gz`, `.tgz`, or `.tar.xz` holds one tar. Extract it, then extract that tar
- For a split archive, give the file that ends with `.001`
- A password never goes in an argument. Write it on the first line of a private file, and pass `--password-file`
- `tool_warnings: true` means that 7-Zip read everything and still found a fault, such as data after the end. Get the file again if you can
- `test` proves the content. `list` proves it only for a single compressed stream, such as gz, bz2, or xz
- 7-Zip shows a line break in a file name as an underscore
- Only 7z and zip take a password. `--encrypt-names` hides the names too, for 7z only
- `update` skips a file that is older than its entry. Pass `--replace-older` to take the file from the disk
- `verify` looks for each file from the folder of the checksum file, so keep them together
- The program that `sfx` writes needs `chmod +x` before its first start

Run `ncly describe sevenzip create --json` (or another subcommand) for flags and result schemas.
