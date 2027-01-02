---
status: accepted
---

# D075 Keep Nicely for tools that run on demand

## Context

`media-library-cleaner` shows the difference.
Its `propose()` skips each folder whose name is already correct, at `src/rules.ts:575` of revision `37391a6`.
As Alchemy resources, the renamed films would leave the declared set, so the next run would plan their deletion.
The comparison of 2026-12-05 also found no Alchemy command that runs a task on demand.
Its CLI has `deploy`, `plan`, `destroy`, `drift`, `dev`, `logs`, `state`, `profile`, `provider`, and `unsafe nuke`.
Its `Command.Exec` resource declares `delete: () => Effect.void`, so even a command is a resource with a delete step.

## Decision

Decided 2026-12-05 by Pascal.
Alchemy does not replace Nicely.
Alchemy reconciles declared infrastructure.
It compares the desired state with its stored state, and it deletes a resource that is no longer declared.
Nicely hosts tools that run on demand: batch jobs, reports, file operations, agent tasks, and workflows.

**Rejected.** Nicely's tools as Alchemy resources, for the reasons above.

## Consequences

The original decision records no separate consequence.
