---
name: todoman
description: List, locate, inspect, create, edit, copy, move, complete, cancel and remove local iCalendar tasks.
---

# Todoman

Use local calendar folders without an account, sync service or payment. The program is `todo` from Todoman 4.7.0.
Run `ncly describe todoman <command> --json` for arguments, flags, and result schemas.

- Use `lists` for list names and `list` for all tasks, including finished tasks. Entries start with the relative file path and a tab
- Use that path for `show` to read details or `path` to locate the source file. Ignore temporary numeric IDs
- Use `new` for a summary and `edit` to set location and priority together. Supply priority 0 for none or 1 through 9. Use nonblank summaries and locations without NUL or line breaks. Todoman can supply a default due date
- Use `copy` to keep both tasks or `move` to transfer one. Select a different existing list. For a move, the destination must lack the source filename
- Use `done` for a single nonrecurring task. Use `cancel` to retain a cancelled task. Both count toward `done`
- Use `delete` to omit one task or `flush` to omit all completed and cancelled tasks from the new snapshot

For both `delete` and `flush`, confirm in the terminal or pass `--force`, including with `--dry-run`. Without confirmation, expect exit 2 and `CONFIRMATION_REQUIRED`. Force never replaces an existing folder.

Give a root with 1 to 64 list directories and up to 4 MiB of UTF-8 files. Each .ics file must contain one VTODO.
Use ASCII letters, digits, underscores, dots, @ and hyphens in names. Start with a letter, digit or underscore. Omit links and auxiliary files.

Dry-run each write. Choose a fresh sibling folder. Originals stay unchanged. Use the new folder as input for the next change.
Run `list` again after creation or transfer. A repeated output path fails with `TODOMAN_OCCUPIED`.

On `TODOMAN_RECURRING`, inspect the rule and dates manually. Todoman can generate extra or undated tasks even at COUNT or UNTIL.
Never infer the end of a series from a completed task.
