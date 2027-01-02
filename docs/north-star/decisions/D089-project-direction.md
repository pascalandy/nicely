---
status: accepted
---

# D089 Keep project direction and decisions together

## Context

[D087](D087-page-type-folders.md) grouped the vision, principles, decisions, and a description of the running system under one page type.
The vision mixed the desired outcome with instructions for agents.
The [existing business case](../../../plan/00-business-case.md) covered only logging and telemetry.
A reader could find a rule without knowing which problem it addressed or whether a later choice replaced it.

## Decision

Pascal chose this layout. Recorded 2027-01-02. It replaces [D087](D087-page-type-folders.md).
Keep the project business case, vision, numbered principles, and decision index together in `docs/north-star/`.
Put [How Nicely works](../../reference/how-nicely-works.md) and exact command behavior in reference.
[Place a page](../../INDEX.md#place-a-page) routes each reader to the right folder.

**Rejected.** Keeping the old explanation folder would split project choices between two locations.
Using the logging initiative as the project business case would leave other users and tasks out.

## Consequences

The three project pages remain drafts until Pascal reviews and accepts each one.
A decision records its status and links to later revisions.
The validator rejects pages in the retired folder.
Links to that folder on `main` break unless their owners update them. Links pinned to release tags keep their targets.
The installation redirect stays. The full [D068](D068-verification-map.md#move-a-correction) now serves the address in the v0.26.0 template.
