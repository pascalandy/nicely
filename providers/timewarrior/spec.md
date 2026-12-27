# Timewarrior intervals

All commands require `--data FOLDER` pointing at a trusted local directory. Reads require an initialized database.
Use local dates as YYYY-MM-DD, optionally followed by T and HH:MM or HH:MM:SS. A range takes two dates in increasing order. Durations must be positive.
Avoid numeric tags, duration tokens and tags beginning with four digits and a hyphen.
Import takes a nonempty JSON array of intervals with UTC timestamps in the export format.
Timewarrior assigns IDs from newest to oldest. Export again before using an ID such as `@1`.

| Command | Arguments |
|---|---|
| export, summary, day, week, month, gaps | Optional range |
| tags, get | None. Get reads dom.active |
| start, stop | Optional date and optional tags |
| continue | Optional date |
| cancel, undo | None |
| track | Range and optional tags |
| tag, untag, retag | ID and one or more tags |
| annotate | ID and a single note |
| modify-start, modify-end, move | ID and date |
| modify-range | ID and range |
| lengthen, shorten, resize | ID and duration such as 15min |
| split, fill, delete | ID |
| join | Two distinct IDs |
| import | Regular JSON file |

The first two rows read. All other commands change local files and require confirmation or `--force`.
Use `--dry-run` to check arguments, folder, file availability and program without applying a change.
It returns `dry_run` and `pending_checks`. Timewarrior decides conflicts at execution.

With `--json`, `text` contains the command output and `has_text` indicates whether it is nonempty.
The resulting `intervals` have an ID and UTC start, with optional end, tags and annotation.
`count` gives their number and `active` indicates an open interval. Only export filters this snapshot.
Invalid arguments give `USAGE_INVALID`. Missing timew gives `PREREQ_MISSING`.
An unauthorized write gives `CONFIRMATION_REQUIRED`. Other upstream failures and invalid snapshots give `RUNTIME`.
Inspect the database after a failed write before trying again.
