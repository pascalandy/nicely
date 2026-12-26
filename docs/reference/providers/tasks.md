# Task and calendar providers

Which task and calendar providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `taskwarrior` | external | `task` | `git` | none | Add, change, list, count, import, and synchronize the tasks of a local Taskwarrior list | Distilled; verified with `just distill verify` |
| `khal` | external | `khal` | none | none | Find, preview, create, and import local calendar events | Distilled; verified with `just distill verify` |
