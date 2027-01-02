---
status: accepted
---

# D034 Use the same preparation for simulation and execution

## Context

Separate simulations can approve different destinations. A dry run cannot prove credentials or reserve files.

## Decision

Decided 2026-10-05. Dry run and execution share [preparation](../../reference/contract/operations.md). Dry run checks one invocation; doctor checks the machine. Execution revalidates mutable conditions.

**Rejected.** Separate planning logic, silently skipped checks, and a prior dry run treated as overwrite permission.

## Consequences

Its [cache exception](../../reference/contract/global-flags.md) and pending checks make those limits explicit. Doctor belongs at setup or unexplained failures, not before every call.
