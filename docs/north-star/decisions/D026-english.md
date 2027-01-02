---
status: accepted
---

# D026 Write the repository in English

## Context

The repository is public, and English reaches the most contributors.

## Decision

Decided 2026-10-05, revised 2026-12-18. Public code, comments, docs, and commit messages are in English. User-facing text goes through the catalogs.

Rolling-wave planning notes under `plan/` are exempt, matching [D085](D085-logging-and-telemetry.md), and may use French or English.

The pages under `docs/translations/` are exempt too, because [D086](D086-translate-the-docs.md) translates them from English.

## Consequences

Maintainer planning notes travel with the repo without forcing translation overhead on working plans.
