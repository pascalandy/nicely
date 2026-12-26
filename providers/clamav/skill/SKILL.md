---
name: clamav
description: Scan a local file, download, attachment, or folder for viruses and malware with ClamAV, scan the files of a list, show the type, hash, and contents of a suspicious file, and save a copy of an infected file.
---

# clamav

Use `ncly clamav` to check local files for known malware.
It needs clamscan 1.5.5 or newer (`ncly doctor clamav`), and no account, key, or payment. It never uses the network, and never deletes or moves a file.

## Commands

- Use `ncly clamav scan` for files and folders. Add `--recursive` for subfolders, `--infected` to list only infected and failed files, and `--all-matches` for every signature that matches
- Use `ncly clamav scan-list` when a text file already names the paths, one per line
- Use `ncly clamav inspect` for the type, hash, and contents of one file, such as the files in an archive
- Use `ncly clamav copy` to save a sample of an infected file. Run it with `--dry-run` first. It refuses a clean file

## Know before you scan

- An infected file is a successful scan: read `infected`, never the exit code. Exit 1 means that some files were not scanned. Read `failed` and each result
- Without `--database`, the scan needs the official database of the machine. On `CLAMAV_DATABASE_MISSING`, ask the user to run `freshclam`, which downloads it. `ncly` never does
- The official database takes over 1 GB of memory and several seconds to load, so scan many files in one call
- A clean result means that no signature matched. A damaged or cut archive can read as clean, because ClamAV says nothing about the part that it cannot open
- Encrypted content fails with `CLAMAV_ENCRYPTED`. Ask the user for a decrypted copy, and scan that
- A name that starts with `Heuristics.` is a suspicion, not a known malware
- Files over 100 MB, or with over 400 MB of extracted content, fail with `CLAMAV_SCAN_LIMIT`. Raise the limit with `--max-bytes`
- `skipped` counts symbolic links, special files, and subfolders left out
- Treat a copy as dangerous: never open or run it
