---
status: accepted
---

# D042 Plan work as small reviewable units

## Context

One active planning system removes duplicate queues and keeps every task tied to an owner and proof.

## Decision

Decided 2026-10-09. Revised 2026-10-25 by [D065](D065-backlog-items.md), on 2026-10-30 by Pascal for COR-103, on 2026-12-10 by [D085](D085-logging-and-telemetry.md), and on 2026-12-18 to retire `docs/backlog/` and `just next`.

Active planning and delivery order live in [the rolling-wave plan](../../../plan/01-project.md).
Deferred ideas and revisit conditions live in [docs/reference/ideas.md](../../reference/ideas.md).

**Rejected.** Keeping two competing queues (`docs/backlog/` and `plan/`) once Rolling Wave Planning took over active delivery.

## Consequences

`just status` reports rule indexes, and `just docs-audit` prints the full documentation health report.
[dev-preferences.md](../../reference/dev-preferences.md#merge-after-an-independent-review) owns pull-request sizing.
