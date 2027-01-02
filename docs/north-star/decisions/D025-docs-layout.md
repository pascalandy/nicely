---
status: accepted
---

# D025 Split the docs by question, and plan by rolling waves

## Context

One owner prevents repeated rules.

## Decision

Decided 2026-10-05, revised 2026-10-09 and 2026-12-18. Give each question and decision its own file under [the documentation rules](../../reference/dev-preferences.md#keep-the-docs-a-tower). [AGENTS.md](../../../AGENTS.md#find-what-you-need) maps owners, [plan/01-project.md](../../../plan/01-project.md) holds active waves, and [docs/reference/ideas.md](../../reference/ideas.md) holds deferred ideas.

**Rejected.** Specs inside milestones, one combined guide, or one file for all decisions. Each repeats rules or loads unrelated context.

## Consequences

Small files let agents read only what they need. A provider's spec stays with its code.
