---
status: accepted
---

# D070 Call each tool that Nicely distills a provider

## Context

An Alchemy provider teaches its engine one external system.
A Nicely provider teaches agents and humans one tool.
Extension says only that core grows, and not what the commands are for.

## Decision

Decided 2026-12-05 by Pascal, after a comparison of Nicely with [Alchemy](https://alchemy.run).
Revised 2026-12-06 by [D076](D076-rename-before-pilot.md), which brings the rename before the first pilot.
Nicely distills a tool into `ncly` commands.
Once distilled, the tool is a provider to Nicely.
Provider replaces extension as the name of these commands, and the word extension is retired.
A tool is only the external thing that a provider distills, such as a CLI or an HTTP API, and never the provider.
The [glossary](../../glossary/01-taxonomy.md) defines provider, tool, and distillation.

**Rejected.** Extension and provider side by side, which gives one thing two names.
Alchemy's meaning of provider, because Nicely reconciles no declared state, as [D075](D075-on-demand-tools.md) decides.

## Consequences

The code, the contract, and the manifest keep the word extension until a later pull request renames them.
That pull request comes after the first pilot of [D073](D073-providers-in-the-repository.md).
