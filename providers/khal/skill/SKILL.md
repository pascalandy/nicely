---
name: khal
description: Find appointments, check a calendar, preview an ICS file, or add and import local calendar events.
---

# Khal

Khal 0.14.1 works offline without an account, payment or key. Use a directory of regular .ics files. Times are UTC. The provider uses a private index and ignores your normal Khal configuration.

- Use `ncly khal list` for a date range, `ncly khal at` for one instant and `ncly khal search` to find text
- Use `ncly khal calendar` for a month grid with an agenda and `ncly khal printcalendars` to list the visible calendar folders in a parent directory. Folder names must follow the UID rules below
- Use `ncly khal printics` to preview a file without importing it
- Use `ncly khal new` for a timed event. Choose a stable run identifier and reuse it after a lost answer
- Use `ncly khal import` for one standalone VEVENT with a DTSTART and UID, without nested components

Both writes use UID.ics. Start the UID with a letter or digit. Use up to 150 ASCII letters, digits, dots, underscores, hyphens or @ signs. Try a dry run first. Only use `--force` to replace that file deliberately.
If another file already contains the UID, resolve the duplicate before writing. Even `--force` cannot redirect a write to a different file name.
