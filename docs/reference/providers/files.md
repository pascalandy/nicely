# File and disk providers

Which file and disk providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `ddrescue` | external | `ddrescue` | none | none | Rescue data from damaged regular files, and map, resume, or fill the copy | Distilled; verified with `just distill verify` |
| `detox` | external | `detox` | none | none | Clean filenames, preview renames, and inspect cleaning sequences | Distilled; verified with `just distill verify` |
| `duf` | external | `duf` | none | none | Show the space and inodes of mounted filesystems, and list mounts with their options | Distilled; verified with `just distill verify` |
| `duplicity` | external | `duplicity`, `gpg` | none | none | Back up local folders, verify data, restore versions and retain selected chains in a copy | Distilled; verify with `just distill verify` |
| `dust` | external | `dust` | none | none | Find what takes disk space, the largest files and folders, file types, file counts, and newest times | Distilled; verified with `just distill verify` |
| `f2` | external | `f2` | none | none | Preview, apply and undo batch renames, move files and recover empty folders | Distilled; verified with `just distill verify` |
| `fd` | external | `fd` | none | none | Find local files and folders, list their details, and print their paths through a template | Distilled; verified with `just distill verify` |
| `file` | external | `bzip2`, `file`, `gzip`, `sha256sum`, `xz` | none | none | Identify files, inspect compressed content, and compute and verify SHA-256 checksums | Distilled; verified with `just distill verify` |
| `jdupes` | external | `jdupes` | none | none | Find duplicates, share extents, link or split files and manage hash databases | Eleven jobs verified. Deletion needs SDK trash support (COR-629). The verifier rejects symbolic links in output trees |
| `ncdu` | external | `ncdu` | none | none | Save the disk usage of a folder as a JSON export, and check, sum up, or compress such an export | Distilled; verified with `just distill verify` |
| `organize` | external | `organize` | none | none | Check, show and list rules, preview file changes and apply selected rules | Distilled; verified with `just distill verify` |
| `rename` | external | `perl-rename`, `git` | none | none | Rename, copy, or link many files by one rule for their names. Move one tracked file with Git. Linux only | Distilled; verified with `just distill verify` |
| `ripgrepall` | external | `rga`, `rg`, `pandoc`, `pdftotext`, `ffmpeg`, `ffprobe` | none | none | Search local documents, archives and media, count matches and list extraction adapters | Distilled; verified with `just distill verify` |
| `rmlint` | external | `rmlint` | none | none | Report duplicate and empty files or folders, compare and hash files, replay reports, and inspect cleanup text | Distilled; verified with `just distill verify` |
| `rsync` | external | `rsync` | none | none | Copy, sync, compare, snapshot, and list local files and folders, and make batch updates | Distilled; verified with `just distill verify` |
| `testdisk` | external | `testdisk` | none | none | List the partitions of a raw disk image file with TestDisk, and save its log | Distilled; verified with `just distill verify` |
| `tmsu` | external | `tmsu` | none | none | Tag files, find matches and duplicates, and repair tag records | Distilled; verified with `just distill verify` |
| `trashcli` | external | `trash-put` | none | none | Move local files and folders to the trash instead of deleting them | Distilled; verified with `just distill verify` |
| `unison` | external | `unison` | none | none | Synchronize two local folders, resolve conflicts or limit updates to one path | Distilled; verified with `just distill verify` |
| `vdirsyncer` | external | `vdirsyncer` | none | none | Inspect a local folder pair, discover its collection, and sync calendars, contacts or metadata into a fresh copy | Distilled; verified with `just distill verify` |
