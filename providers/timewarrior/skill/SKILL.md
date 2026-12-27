---
name: timewarrior
description: Track work time, edit tagged intervals, find gaps and report hours in a local Timewarrior database.
---

# Timewarrior

Access is open. Choose a trusted database folder with `--data`. Use an initialized database for reads.
Dates use local time, for example `2025-01-02T09:00`. Give ranges as two dates without a separator.
Use durations such as `15min`. Read `export` immediately before editing because IDs move after changes.
Preview writes with `--dry-run`, then authorize with `--force`. After an interrupted write, inspect the database before retrying.
Reports include the original text. The interval list covers the whole database except for a filtered export.

- `export` | Export intervals as JSON
- `summary` | Summarize time by interval
- `day` | Chart hours by day
- `week` | Chart hours by week
- `month` | Chart hours by month
- `gaps` | Show untracked time
- `tags` | List tags in use
- `get` | Check whether tracking is active
- `start` | Start tracking with optional tags
- `stop` | Stop tracking or remove selected active tags
- `track` | Record a closed interval
- `continue` | Resume the last interval
- `cancel` | Discard active tracking
- `tag` | Add tags to an interval
- `untag` | Remove tags from an interval
- `retag` | Replace the tags of an interval
- `annotate` | Set an interval note
- `modify-start` | Change the start of an interval
- `modify-end` | Change the end of an interval
- `modify-range` | Replace both interval boundaries
- `move` | Move an interval to a new start
- `lengthen` | Extend an interval by a duration
- `shorten` | Reduce an interval by a duration
- `resize` | Set the duration of an interval
- `split` | Divide an interval in two
- `fill` | Extend an interval into adjacent gaps
- `join` | Combine two intervals
- `delete` | Delete an interval
- `import` | Import intervals from a JSON file
- `undo` | Reverse the last change
