---
name: atool
description: Unpack any common archive without a mess of loose files, zip each folder on its own, compare two archives, convert an archive to another format, or read one file inside an archive.
---

# atool

Use `ncly atool` when one command must fit many archive formats, or for a job that the tool of one format lacks. It needs atool 0.39.0 or newer (`ncly doctor atool`), no account, and no key.
atool starts one helper for each format, such as `tar`, `unzip`, `7z`, or `unrar`. A missing helper gives `PREREQ_MISSING` with its install command.
For an archive with a password, use the `ouch` or `sevenzip` provider. atool cannot give one.

## Commands

- `ncly atool list <archive>...`: read names, kinds, and sizes before you unpack
- `ncly atool extract <archive>...`: unpack with one item for each archive. Loose files get a folder named after the archive
- `ncly atool extract-to <folder> <archive>`: put the content in the folder itself
- `ncly atool cat <archive> [<member>...]`: read a text file inside an archive, up to 1 MB
- `ncly atool diff <first> <second>`: compare the content of two archives, also of two formats
- `ncly atool create <output> <input>...`: pack files and folders. The extension chooses the format
- `ncly atool create-each <input>... --format <format>`: make one archive for each input
- `ncly atool repack <archive> <output>`: convert an archive, such as a rar to a zip
- `ncly atool repack-each <archive>... --format <format>`: convert many archives

Run `--dry-run` before you write. It does the whole work in the temporary folder, so it also finds damage and gives the real sizes.

## Formats

- Several files: `tar`, `tar.gz`, `tar.bz2`, `tar.xz`, `tar.lzma`, `tar.lzo`, `tar.7z`, `zip`, `jar`, `7z`, `cpio`, and `a`
- One file: `gz`, `bz2`, `xz`, `lzma`, and `lzo`
- Read only: `rar`, `tar.Z`, and `Z`

Other formats that atool names, such as `lz`, `lha`, `arj`, `cab`, `deb`, `rpm`, and `ace`, are not offered. For `zst`, use the `ouch` provider.

## Limits

- No command deletes an input or an archive
- `extract` and `extract-to` never replace a file. An existing name stops the call before any write
- An archive with a name that leaves the folder, a member below a link, or a device is refused whole
- `zip`, `jar`, and `7z` store the content behind a link to a file. `repack` refuses to lose the links of a tar
- `a` holds files only. `cpio` and `lzo` have no `cat`
- `repack` compares names, kinds, links, and bytes. It does not compare modes, and `7z` keeps few of them
- A changed byte stays unseen in a plain `tar`, a `cpio`, or an `a`, which have no checksum
- `list` reads the table of an archive, not its data. Use `extract --dry-run` to test it
- Read `bytes` in the answer of `list` before you unpack an archive that you do not trust. No limit stops a very large one
- The client needs GNU tar and GNU cpio. It was proven on Linux only
