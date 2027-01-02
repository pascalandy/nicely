---
status: accepted
---

# D055 Complete an extension's values from a list command

## Context

Agents and completion need the same data.

## Decision

Decided 2026-10-13. Reuse a qualifying list command through `values_from`, under [Completion values](../../reference/contract/completion-values.md). Free network reads qualify; writes and billing do not. Core dispatches the exact extension it checked.

**Rejected.** Cobra's private completion protocol, stale static values or caches, and proxy commands. A second `ncly` discovery could run a different installation than the one checked.

[D064](D064-shared-domains.md) revised this rule for shared domains. [D071](D071-tool-named-providers.md) retires that design.

## Consequences

Reuse works across domains and languages without a second protocol. Suggestions do not constrain valid input.
