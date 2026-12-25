---
name: taskwarrior
description: Add, change, complete, delete, list, count, or import tasks of a Taskwarrior to-do list, and show its projects, tags, due dates, reports, and history.
---

# taskwarrior

The provider needs `task` 3.5.0 or later, and no account. It works on the task list of the user. To work on another list, pass `--data` and `--taskrc`.

## Read

- Start with `ncly taskwarrior report next`, or `overdue`, `waiting`, and the other names that `reports` lists. A report hides waiting tasks and follows the active context, unless the filter holds an ID or a UUID
- `export` gives every matching task, also completed and deleted ones, without the context
- A filter is a list of words, such as `project:Home +shop due.before:friday`. A plain word searches the description and the notes
- Pass a filter word that starts with `-`, such as `-BLOCKED`, after `--`
- Keep the UUID of a task. A working ID changes after `refresh`, or when the user runs a report
- Use `get` for one value, `info` for the history of one task, and `values` for the projects or tags in use
- Use `stats`, `summary`, `history`, and `timesheet` for numbers, and `burndown`, `history-chart`, and `calendar` for a drawing

## Change

- Give `add`, `log`, and `duplicate` a `--run-id`. A repeat with the same ID gives the first answer and adds no second task
- Dry-run a change first. It runs on a private copy and shows the tasks as they would be
- `delete`, `purge`, `denotate`, `undo`, and any change of three tasks or more need `--force`. Ask the user first
- `delete` keeps the task with the status deleted. `purge` removes a deleted task for good
- `undo` reverts only the last change. A `sync` makes all earlier changes final
- A recurring task gets its due copies at a `refresh`, or when the user runs a report. The same moment deletes expired tasks, so `refresh` then needs `--force`
- Taskwarrior reads backslashes and quotes itself. A text that it would change is refused, and `import` can store it
- A change of one recurring copy leaves the others alone. Pass `--recurrences` and `--force` to change them too

## Move and set up

- `import` reads JSON, such as the `tasks` of an `export`. A task with a known UUID replaces what the list holds, and needs `--force`
- `import-v2` reads the files of Taskwarrior 2 in the data folder
- `sync` exchanges changes through a folder or a git repository of this machine. It refuses a server, a cloud bucket, and a named git remote
- `config set` and `context define` write the config file. They need `--force` to replace an entry
- A person writes a secret in the config file. No command shows or takes one

The provider never runs the hooks of the user. Tell the user when a hook matters, such as one that starts a timer.
