---
status: accepted
---

# D083 Separate official providers from custom providers

## Context

Pascal is both the maintainer and a user of Nicely.
One prompt for both kinds let a private tool reach a public pull request.
It also made a user keep a branch of Nicely for their own provider, and rebase it at each release.
The decision lived only in the notes of an agent, so the docs still said that each provider lives in this repository.

## Decision

Decided 2026-12-06 by Pascal, recorded 2026-12-09.
A provider is official or custom, and each kind has its own prompt.

1. An **official provider** ships with Nicely. It lives in `providers/<name>/` of this repository, and a pull request adds or changes it
2. A **custom provider** is one that its user builds and keeps. It lives in `~/.config/nicely/providers/<name>/`, which Nicely reads and never versions
3. Custom means that the user keeps it, not that it is secret. No user needs a repository for it, as with the global justfile of `just` or the source folder of `chezmoi`
4. `~/.config/nicely/` holds everything that the user owns: `config.toml` with the look and the theme of [D080](D080-looks-and-themes.md), `config.local.toml`, and `providers/`. It honors `XDG_CONFIG_HOME` on macOS and Linux, as [Configuration](../../reference/contract/configuration.md) says
5. [The prompt of an official provider](../../how-to/official-provider.md) ends with a pull request to Nicely. The prompt of a custom provider comes with [COR-642](../../../plan/waves/W801-custom-providers.md), and opens none
6. Only an official provider changes the tool graph and the `use-nicely` skill, because they serve every user

**Rejected.** One prompt with a line that selects the kind, because a wrong value publishes a private tool.
A branch of the user's checkout for a custom provider, which conflicts at each rebase.
A provider repository for each custom provider, which [D073](D073-providers-in-the-repository.md) retires.

## Consequences

**Revises.** [D073](D073-providers-in-the-repository.md), which keeps each provider in this repository: that rule now holds for official providers only.
[D082](D082-distill-without-questions.md), whose prompt moves from `README.md` to `docs/official-provider.md`, and whose rule 6 now holds for official providers only.
