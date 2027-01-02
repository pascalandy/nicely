---
status: accepted
---

# D071 Name a provider after its tool

## Context

An agent that knows a tool finds its provider under the same word.
A family word such as `media` hides which tool answers a command.

## Decision

Decided 2026-12-05 by Pascal.
Revised 2026-12-06 by [D076](D076-rename-before-pilot.md), which brings the rename before the first pilot.
A provider takes the name of its tool, in one word, such as `ncly jellyfin` or `ncly mlc`.
A first-party provider that spans several tools keeps a one-word job name: `agent`, `transcript`, `skill`, and `video`, whose verb keeps `ncly video convert`.
Alchemy names its core `Command` and `ai` providers by their job in the same way.

**Revises.** [D003](D003-domain-first.md) keeps `ncly <name> [<resource>] <verb>`, where `<name>` is the provider's name.
[D064](D064-shared-domains.md) and its milestone [M23](../../milestones/M23-shared-domains.md) retire, because each provider owns its whole root.

**Rejected.** A family and a job name for every provider, as D064 chose.

## Consequences

The manifest keys `domain` and `name` collapse into this one name.
The contract change that removes the split comes after the first pilot of [D073](D073-providers-in-the-repository.md).
Until then, [Extension identity](../../reference/contract/provider-identity.md) keeps the split, and its rule that neither part names the wrapped tool.
