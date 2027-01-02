---
status: superseded
---

# D087 File each doc page in the folder of its type

## Context

A reader finds a page by need: a task, a fact, or a reason.
Pascal uses the same folders in his other repositories, so agents learn one layout.

## Decision

Replaced by [D089](D089-project-direction.md).

Decided 2026-12-24 by Pascal. `docs/` holds one folder per page type: `tutorial/`, `how-to/`, `reference/`, and `explanation/`.
[Place a page](../../INDEX.md#place-a-page) holds the full rule.
These folders replace `docs/north-star/` and the loose pages at the root of `docs/`.
The rule of [D025](D025-docs-layout.md) stays: each question and each decision keeps its own file.

**Rejected.** A folder for maintainers beside loose user pages. The folder name `north-star` said nothing about the need of the reader.
A short page at every old address. Links that a release pins to its own tag still work, and other old links are rare.

## Consequences

- The glossary lives in `docs/glossary/`, because every page type uses its terms
- `docs/milestones/`, `docs/qa/`, and `docs/tool-graph/` stay in place, because they hold archives, evidence, and data that tools read
- Two short pages stay at old addresses: `docs/installation.md` for the `use-nicely` skill, and D068 for the template of v0.26.0
