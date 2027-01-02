---
status: accepted
---

# D041 Keep first-party extensions in the Nicely repository

## Context

One checkout and pull request can change the young SDK and its consumer together.

## Decision

Decided 2026-10-09. Keep first-party extensions in `extensions/<name>/`, in core's Go module and official tap. [Architecture](../../reference/architecture.md#code-map) assigns their files; lint enforces the `internal/` boundary.

**Rejected.** Separate repositories would require several pull requests per SDK change.

## Consequences

Revised 2026-12-05 by [D073](D073-providers-in-the-repository.md), which keeps every provider under `providers/<name>/`.
