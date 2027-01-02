---
status: accepted
---

# D054 Find the skills of installed extensions through ncly describe

## Context

Host discovery stays private while `skill` sees exactly the selected extensions. Slug-named skills need no separate lookup, under [Extension identity](../../reference/contract/provider-identity.md). Folders permit resources beside `SKILL.md`; the bundled `nicely` skill also teaches the skill domain.

## Decision

Decided 2026-10-12. The `skill` extension gets installed skill folders through `ncly describe`, under [Extensions](../../reference/contract/providers.md) and [ncly skill](../../../providers/skill/spec.md#ncly-skill).

**Rejected.** Public SDK discovery, environment-injected inventories, duplicate `PATH` scans, and a lone skill file without its resources.

[D064](D064-shared-domains.md) revised this rule for shared domains. [D071](D071-tool-named-providers.md) retires that design.

## Consequences

M03 therefore precedes M04.
