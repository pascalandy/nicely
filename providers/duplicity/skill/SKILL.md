---
name: duplicity
description: Make local full and incremental backups, inspect chains, list saved files, verify bytes, restore an earlier version, or keep fewer backups in a new copy.
---

# Duplicity

Use Duplicity 3.2.2 or newer on trusted local folders. It checks GnuPG at startup, so gpg 2.4.9 or newer must be available. No account or payment is needed.
Run `ncly describe duplicity <command> --json` for each command's flags, arguments, and result schemas.
Backups are **unencrypted**. Keep the repository on protected storage.
Backup and restore commands write only to a new folder outside their inputs. Allow space for a complete repository copy and dry-run first.
Keep the previous folder until you have verified the new one.
Allow temporary space for a full restore during verification and backups without exclusions.
An exclusion skips that comparison. Check the restored selection separately.

- Start with an empty repository folder and use `ncly duplicity backup` to choose full or incremental automatically. An exclusion pattern can skip temporary files
- Use `ncly duplicity full` for a new independent chain or `ncly duplicity incremental` to append changes. Supply Unix seconds later than the previous backup. Continue with the same source tree, since Duplicity accepts a relocated source
- Use `ncly duplicity status` to inspect chains and `ncly duplicity list` for saved paths
- Use `ncly duplicity verify` to compare actual file contents. A mismatch fails the command. Timestamps and permissions are ignored
- Use `ncly duplicity restore` to recover a folder, optionally at an earlier Unix time or for one relative path. A selected path appears under its basename. Restored files and folders keep only owner permissions
- Use `ncly duplicity cleanup` for orphaned volumes, `ncly duplicity prune` to keep recent full chains, `ncly duplicity trim` to drop only older increments, or `ncly duplicity expire` for a Unix time cutoff. Each requires confirmation or force and removes files only from the separate copy. When authorized, it can also replace an existing destination folder outside the repository

For retention dry runs, read `pending_checks[].id`. The value `duplicity.run` means a new folder. The value `duplicity.replace` means replacement of the entire destination folder.

The count is the number of backup sets for status, paths for list, compared entries for verify, or top-level entries in the written folder.
