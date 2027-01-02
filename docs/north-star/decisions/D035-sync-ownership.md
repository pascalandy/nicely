---
status: accepted
---

# D035 Track ownership when synchronizing files

## Context

Ownership permits removal of stale outputs without deleting user work.

## Decision

Decided 2026-10-05. Persistent synchronization tracks managed files and detects user edits before replacement or removal. Stage and validate each destination, then publish it atomically under its lock. Unrelated destinations are not one transaction. Each synchronization capability must specify its publication boundary and recovery.

**Scope update, 2026-10-17.** [COR-622](../../reference/ideas.md#core-ideas) defers persistent synchronization. [XT-104](../../reference/ideas.md#parked-providers) builds disposable cache without a persistent mirror. Future persistent writes still require these guarantees.

**Rejected.** Whole-destination replacement without ownership, indefinite retention of stale outputs, and visible file-by-file publication.

## Consequences

Atomic publication prevents incomplete results from reaching readers.
