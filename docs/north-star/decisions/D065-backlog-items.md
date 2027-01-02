---
status: accepted
---

# D065 Release versions and retirement of the legacy backlog folder

## Context

One active rolling-wave plan and one deferred-ideas file remove 62 redundant backlog files without losing revisit conditions.

## Decision

Decided 2026-10-25 by Pascal. Revised 2026-12-10 by [D085](D085-logging-and-telemetry.md) and 2026-12-18 to retire `docs/backlog/` and `just next`.
Each capability that ships from Nicely takes the next minor version, starting with v0.24.0.
Patch versions cover intervening fixes.

**Rejected.** New milestones, versions derived from item numbers, and keeping a 62-file legacy backlog folder beside `plan/`.

## Consequences

A provider maintained in its own repository, such as `ncly-video-convert`, keeps its own versions.
Active planning and delivery order live in [plan/01-project.md](../../../plan/01-project.md).
Deferred `COR-6xx` and `XT-6xx` ideas live in [docs/reference/ideas.md](../../reference/ideas.md), and frozen milestone history stays in [docs/milestones/](../../milestones/README.md).

**Revises.** [D042](D042-milestones-and-cards.md) and [D043](D043-milestone-versions.md) replace milestone versions with the next minor per shipped capability.
