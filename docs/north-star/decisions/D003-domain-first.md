---
status: accepted
---

# D003 Put the domain first and keep one verb per action

## Context

Domain help limits what an agent must read.

## Decision

Decided 2026-10-05. Use `ncly <domain> [<resource>] <verb>`, singular nouns, and one verb per action, as [Usage](../../reference/contract/usage.md) defines.
Revised 2026-12-05 by [D071](D071-tool-named-providers.md), which makes the first word the name of a provider.

**Rejected.** Verb-first commands and imported scripts that keep a different grammar.

[D064](D064-shared-domains.md) revised this rule for shared domains. [D071](D071-tool-named-providers.md) retires that design.

## Consequences

Consistent verbs, drawn from `gh`, make other domains predictable.
