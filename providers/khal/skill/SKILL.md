---
name: khal
description: Find appointments, check a calendar, preview an ICS file, or add and import local calendar events.
---

# Khal

Khal 0.14.1 works offline without an account, payment or key. Use a directory of regular .ics files. Times are UTC. The provider uses a private index and ignores your normal Khal configuration.

- Use `ncly khal list` for an inclusive date range (repeat a date for one day), `ncly khal at` for one instant and `ncly khal search` to find text
- Use `ncly khal calendar` for a month grid with an agenda and `ncly khal printcalendars` to list the visible calendar folders in a parent directory. Names can include spaces and accents. Check `skipped` for names that Khal cannot hold, such as one with a quote, an outer space or a line break
- Use `ncly khal printics` to preview a file without importing it
- Use `ncly khal new` for a timed event. Choose a stable run identifier and reuse it after a lost answer
- Use `ncly khal import` for invitations, holidays and recurring appointments. Each UID produces one file, including its exceptions. Khal hashes filenames for UIDs with spaces or slashes

For new events, start the run ID with a letter or digit. Use up to 150 ASCII letters, digits, dots, underscores, hyphens or @ signs. Try a dry run first. Only use `--force` to replace that file deliberately.
If another file already contains the UID, resolve the duplicate before writing. Even `--force` cannot redirect a write to a different file name.

Check `complete` and `skipped` before relying on an agenda. Links to regular input files are readable. Resolve damaged files before treating the result as complete.
Dry runs import privately and check every destination. Read `outputs` for all planned or saved paths. On a publication failure, check the saved paths before retrying. The first path is also available as `output`.
