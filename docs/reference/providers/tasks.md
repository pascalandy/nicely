# Task and calendar providers

Which task and calendar providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `khal` | external | `khal` | none | none | Find, preview, create, and import local calendar events | Distilled; verified with `just distill verify` |
| `taskwarrior` | external | `task` | `git` | none | Add, change, list, count, import, and synchronize the tasks of a local Taskwarrior list | Distilled; verified with `just distill verify` |
| `thingscli` | external | `sqlite3`, `things-cli` | none | none | Read, search and export views from a local Things database | Distilled; verified with `just distill verify` |
| `timewarrior` | external | `timew` | none | none | Track time, edit intervals and report hours | Distilled; verified with `just distill verify` |
| `todoman` | external | `todo` | none | none | Inspect local iCalendar tasks and save changed copies of calendar folders | Distilled; verified with `just distill verify` |
| `todotxtcli` | external | `todo.sh`, `awk`, `basename`, `bash`, `cat`, `date`, `dirname`, `env`, `grep`, `ls`, `mv`, `sed`, `sort`, `tail`, `tr` | none | none | Read todo.txt lists and save changes in a new folder | Distilled; verified with `just distill verify` |
| `watson` | external | `watson` | none | none | Track the time spent on projects with a timer, and report, correct, or merge it with Watson | Distilled; verified with `just distill verify` |
