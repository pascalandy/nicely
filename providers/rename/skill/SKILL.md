---
name: rename
description: Rename many files at once, such as changing an extension, replacing or removing text in file names, reordering their parts, or making them lowercase, and copy, hard-link, or back up files under the new names.
---

# rename

Use `ncly rename` when one rule gives several files their new names. It needs perl-rename 1.16.3 or newer (`ncly doctor rename`), no account, and no key.
perl-rename is another program than `rename` of util-linux and `rename` of Homebrew. Never call those in its place. This provider has no install for macOS.

## Commands

- `ncly rename preview`: see the new names first, and which ones are taken
- `ncly rename apply`: rename the files. It refuses the whole call when a new name is taken
- `ncly rename git`: move one tracked file in a trusted local working tree with perl-rename and Git. Use a normal relative path without a leading `./`. The destination must be absent from disk and the index. The dry run checks Git without staging a change. Inspect both paths and the index after a failed move
- `ncly rename copy`: keep the originals and add copies under the new names
- `ncly rename link`: keep the old names and add the new ones as hard links, without more disk space
- `ncly rename replace`: rename over existing files. Each replaced file stays as a backup. It needs `--force` or a typed yes

Run `preview` or `--dry-run` before you write.

## The rule

- Give `--find` with `--replace`, or `--case`, or all three. The rule changes the name with its extension, and never the folder
- `--find` is plain text. Add `--regex` for a Perl pattern, and quote it for the shell, such as `--regex --find '^(\d+)-(.*)' --replace '$2-$1'`
- Only the first match changes. Add `--all` for each match
- To add text at the end, use `--regex --find '$' --replace .orig`
- No Perl code runs from a rule. For a full Perl expression, the user calls perl-rename without Nicely

## Limits

- Only regular files. Folders and symbolic links are refused
- The call refuses two files that get one name, and a new name that another file of the call has, changed or not. Use two calls to swap names
- The folder must be writable, and its file system must support hard links. FAT and exFAT do not
- A copy keeps the permission bits of its original that the umask allows, and not its dates or extended attributes
- After `RENAME_OUTPUT_CONFLICT`, some files can have both names. No content is lost
