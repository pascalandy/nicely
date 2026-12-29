---
name: unrar
description: Open, unpack, list, or test a RAR archive, also one in several parts or with a password, take one file out of it, or rescue files from a damaged one.
---

# unrar

Use `ncly unrar` for a `.rar` file, a self-extracting RAR program, or a set such as `photos.part1.rar`. It needs the program `unrar` 7.30 or newer (`ncly doctor unrar`), and no account or key.
It only reads RAR. To make an archive, or to open another format, use `ncly sevenzip` or `ncly ouch`.

## Choose a command

- See what is inside, the comment, and the marks of the archive: `ncly unrar list`
- Get everything, or a part by name, size, or time: `ncly unrar extract`
- Get one file at an exact path: `ncly unrar entry`
- Check that a download is intact: `ncly unrar test`

## Know before a call

- For a set of volumes, give the first one, and keep all parts in one folder
- `--entry` and `--exclude` take `*` and `?`. Quote them, so that the shell does not expand them
- `extract` stops before it replaces a file. Pass `--force` to replace all, or `--existing` with `skip`, `update`, or `freshen`
- The dry run of `extract` decodes everything into the temporary folder. So it also finds damage and a wrong password
- A password never goes in an argument. Write it on the first line of a private file, and pass `--password-file`
- For a damaged archive, `extract --keep-broken` saves what unrar can read. Read `broken_files` in the answer, and do not trust those files
- Two files with one name both stay: the second one gets a name such as `a(1).txt`
- `extract` refuses an entry or a link that leaves the folder. Pass `--skip-links` or `--exclude` to leave it out
- `--lowercase` and `--uppercase` change the names first. Write `--entry`, `--exclude`, and `--strip` in the new case
- Times are in the local time of this machine
- In RAR 4 files, and in archives with encrypted names, a cut exactly between two files stays unseen

Run `ncly describe unrar extract --json` (or another subcommand) for flags and result schemas.
