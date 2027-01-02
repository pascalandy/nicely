---
status: accepted
---

# D044 Let extensions add commands, never change core

## Context

Each command stays understandable from its spec. A cross-process toolbox needs no lifecycle hooks like Pi's in-process agent loop.

## Decision

Decided 2026-10-09. Extensions add commands without hooks that change core or other extensions. Shared behavior keeps its [code-map owner](../../reference/architecture.md#code-map).

**Rejected.** Hooks create permanent protocol obligations before a domain needs them. [COR-615](../../reference/ideas.md#core-ideas) defers them. Use by several commands alone does not transfer behavior to core.

[D064](D064-shared-domains.md) revised this rule for shared domains. [D071](D071-tool-named-providers.md) retires that design.

## Consequences

Core calling a declared completion or status command is contract use, not a hook.
