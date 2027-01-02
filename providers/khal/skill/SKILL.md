---
name: khal
description: Find appointments, check a calendar, preview an ICS file, or add and import local calendar events.
---

# Khal

Khal 0.14.1 works offline without an account, payment, or key. Use a directory of regular `.ics` files. Times are UTC. The provider uses a private index and ignores your normal Khal configuration.

- Use `ncly khal list` for an inclusive date range (repeat a date for one day), `ncly khal at` for one instant, and `ncly khal search` to find non-empty text
- Use `ncly khal calendar` for a month grid with an agenda
- Use `ncly khal printcalendars` to list visible calendar folders in a parent directory; check `skipped` for names Khal cannot hold
- Use `ncly khal printics` to preview an `.ics` file without importing it
- Use `ncly khal new` for a timed event with a stable run identifier that you can reuse after a lost answer
- Use `ncly khal import` for invitations, holidays, and recurring appointments; each UID produces one file, including its exceptions

Run `ncly describe khal <command> --json` for each command's arguments, flags, and result or dry-run schemas.

Check `complete` and `skipped` before relying on an agenda. Resolve damaged files before treating the result as complete.
Try a dry run first when writing. Replacing an existing event file with the same UID requires confirmation or `--force`. Khal refuses to replace a file with a different UID, multiple event UIDs, an unreadable UID, or unrelated calendar components such as tasks or journals. If another file holds the same event UID, resolve the duplicate even if its recurrence rule is invalid.

Dry runs import privately and check every destination. Read `outputs` for all planned or saved paths. Batch publication stages all outputs and rolls back on collision so no partial batch is left behind.
