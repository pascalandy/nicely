---
name: watson
description: Track working time with Watson. Start, stop, or cancel a timer, record past hours, report the time per project, tag, or day, and correct, rename, or merge recorded times.
---

# watson

The provider needs `watson` 3.0.2 or later, and no account. It works on the time records of the user. To work on another folder, pass `--data`.

## Read

- `status` shows the running timer. `log` lists each recorded frame with its ID
- `report` sums a range by project and tag, and `aggregate` does it for each day. Use them for "how long did I work on this"
- Without a range, each covers the last seven days. `log` and `report` take `--period all` for everything up to today. Each takes `--from` and `--to`, also for a frame in the future
- `log` leaves out a frame that crosses the edge of the range, such as one over midnight. `report` and `aggregate` count its part inside
- The running timer counts only with `--current`
- A frame with two tags counts fully for each tag, so the tags can sum to more than the project
- Use `projects` and `tags` before you write, so that you reuse a name and its exact spelling

## Change

- Dry-run a change first. It runs on a private copy and shows the result
- `start` measures from now. Use `add` for past work
- A time without an offset is local time. Check the `start` and `stop` of the answer
- `cancel`, `remove`, and a `rename` to a name in use need `--force`. Each loses data for good, so ask the user first
- `add` asks for `--force` when an identical frame exists. After a lost answer, check `log` before a repeat
- `rename` leaves the running timer alone
- To correct a frame, `add` the right one, then `remove` the wrong one
- `merge` adds the frames of another `frames` file. It refuses a file whose frame differs from yours under the same ID. A human settles that with `watson merge`
- The provider writes no `.bak` file, which Watson itself does

## Not here

- Synchronization with a server, the editor, and the config stay with `watson` itself
- The config of the user still applies, such as default tags or a stop before each start
