---
status: accepted
---

# D061 Ship the smallest useful capability before its variants

## Context

[PR #156](https://github.com/pascalandy/nicely/pull/156) found brainstormed variants had become first-release requirements.

## Decision

Decided 2026-10-17. Start with one concrete job and its necessary inputs, outputs, and steps. Each variant needs its own observed use. Each backlog item delivers a useful increment without later items as acceptance criteria.

Keep deferred capabilities in [the backlog](../../reference/ideas.md), as 6xx Idea items or under an item's Later, each with its revisit condition.
They remain options rather than obligations. Keep Idea items outside the queue. The repository plan remains authoritative over old issues.

**Rejected.** A Codex-only product, all variants hidden in one card, safety or proven workflows removed for line counts, and a new deferral framework. Nicely remains a CLI toolbox.

## Consequences

Scope cuts retain applicable safety guarantees:

- Key grants and source identity
- Durable intent before paid effects, verified results, inspection, and refusal of unknown repeats
- Dry run, truthful exits, cancellation, output validation, and overwrite consent
