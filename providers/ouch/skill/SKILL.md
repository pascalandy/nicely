---
name: ouch
description: Zip files or folders, make or unpack a zip, 7z, tar.gz, or other archive, unpack a rar, open a zip with a password, or see what an archive holds.
---

# ouch

Use `ncly ouch` when the job is an archive of several files, or when the format is unknown or unusual. It needs ouch 0.8.3 or newer (`ncly doctor ouch`), no account, and no key.
For one gz, xz, or zst file with its own options, such as an integrity test, use the `gzip`, `xz`, or `zstd` provider.

## Commands

- `ncly ouch compress <output> <input>...`: pack files and folders. The extensions of the output choose the format
- `ncly ouch decompress <folder> <archive>...`: unpack whole archives into a new or existing folder. Use `.` for the current folder
- `ncly ouch list <archive>...`: read the names and kinds before you unpack
- `ncly ouch tree <archive>`: show the content to a human as a drawn tree

The output or the folder comes first. Run `--dry-run` before you write. The dry run of `decompress` extracts into the temporary folder, so it also finds damage and a wrong password.

## Formats

- Several files: `tar`, `zip`, `7z`, and `rar`. ouch reads rar and never writes it
- One file: `gz`, `bz2`, `bz3`, `lz4`, `xz`, `lzma`, `lz`, `sz`, `zst`, and `br`. Chain them after an archive format, such as `tar.zst`
- A level changes only `gz`, `bz2`, `xz`, `lzma`, `lz`, `zst`, and `br`

## Limits

- `compress` cannot encrypt. ouch takes a password there and ignores it, so this command has no such flag
- `7z` keeps no permission bits, and stores the content of a link instead of the link
- Inputs and archives always stay. No command deletes them
- `decompress` keeps a link of an archive as it is, also when it names a path outside the folder. Read `links` in the answer before you use an archive that you do not trust
- A changed byte stays unseen in a format without a checksum: plain `tar`, and the `zst` and `lz4` that ouch writes. Data after the end stays unseen in `zip`, `7z`, `rar`, `br`, and `lzma`
- A `zip` keeps no mode of a folder, so a private folder comes back readable for others. Use a tar format for private folders
- `decompress` follows the umask, and a replaced file keeps its own mode
- Each command decodes to disk first. Allow free space for the content twice, in the output folder or in the temporary folder
- `--max-bytes` stops a small archive that grows too much. For rar, the check comes after the extraction
- `--gitignore` follows every Git ignore file that applies, also the personal one of the user. Its dry run counts the ignored files too
