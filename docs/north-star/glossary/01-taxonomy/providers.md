# Provider terms

This part of the [taxonomy](../01-taxonomy.md#core-core) holds the Providers family of the core context.

- Bundled provider
  - Def: a provider inside `ncly`, today only `skill`
- Custom provider
  - Def: a provider that its user builds and keeps in `~/.config/nicely/providers/<name>/`, which Nicely reads and never versions
  - Avoid: private provider; local provider; personal provider
  - Is not: a provider repository; a secret, since custom means that the user keeps it
  - Why: D083
- Default provider
  - Def: an external provider that ships with Nicely
- External provider
  - Def: an executable `ncly-<slug>` beside its manifest
- First-party provider
  - Def: a provider of this repository, such as `agent`
- Foundational provider
  - Def: a provider that other providers need
- Official provider
  - Def: a first-party provider, as its users see it: it ships with Nicely, and a pull request adds or changes it
  - Avoid: public provider
  - Is not: a custom provider
  - Why: D083
- Provider
  - Def: commands that a manifest adds to core, to teach agents and humans one tool or job
  - Avoid: extension and its bundled, default, external, or first-party forms; plugin; add-on; module
  - Is not: an Alchemy Provider, which reconciles declared state; a Pi extension
  - Why: D070 and D076. Wire names keep extension until contract version 2
- Provider name
  - Def: a provider's tool in one word, such as `jellyfin`, or a multi-tool first-party provider's job, such as `video`
  - Avoid: domain; extension name, slug, or root; named or whole-domain extension
  - Why: D071 merges the manifest's `domain` and `name` at the contract change
- Provider repository
  - Def: the Git repository of one external provider outside Nicely
  - Avoid: extension repository
- Provider template
  - Def: the Copier template of a provider repository
  - Avoid: extension template
