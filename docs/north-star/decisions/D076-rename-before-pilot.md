---
status: accepted
---

# D076 Rename extension to provider before the first pilot

## Context

Two words for one thing confuse the owner while he reads the code and the docs.
A pilot written under the old names would need the same rename later.

## Decision

Decided 2026-12-06 by Pascal.
The rename of [D070](D070-provider.md) lands now, before the first pilot of [D073](D073-providers-in-the-repository.md), in two pull requests:

1. The first pull request renames paths, packages, identifiers, skills, and docs. It changes no wire name.
2. Contract version 2 renames the wire names, such as `EXTENSION_INVALID`, and merges the manifest keys `domain` and `name`.

**Revises.** [D070](D070-provider.md) and [D071](D071-tool-named-providers.md), which put the rename and the contract change after the first pilot.
[D073](D073-providers-in-the-repository.md) tied the move of first-party code to `providers/` to the contract change. The move now comes first.

**Rejected.** One pull request for both steps, which mixes a rename that changes no behavior with a change of the contract.

## Consequences

Until contract version 2, the wire names keep the word extension, and so does `TestExtension`, the test that `just signoff` replays at recorded commits.
The design vocabulary also trades the generic term extension for plugin, so the word leaves the docs.
