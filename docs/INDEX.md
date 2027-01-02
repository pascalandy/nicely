# Documentation

Which document should you read for your task?

## How-to guides

| Page | Answers |
|---|---|
| [Install Nicely](how-to/installation.md) | How to install `ncly`, shell completions, and providers on macOS or Linux |
| [Manage keys and grants](how-to/keys.md) | How to store API keys, grant them to providers, or pass them through `fnox exec` |
| [Add an official provider](how-to/official-provider.md) | How to propose or distill an official provider with `distill-a-provider` and `just distill` |
| [Translate the docs](how-to/translations.md) | How to update a translated page or add a language |

## Reference

| Page | Answers |
|---|---|
| [How Nicely works](reference/how-nicely-works.md) | Why Nicely pairs a minimal core with external providers, shared contracts, and layered checks |
| [Commands and skills](reference/commands.md) | Core commands, global flags, bundled skills, and cancellation limits |
| [First-party providers](reference/providers.md) | Every provider in `providers/`, its required programs and keys, and its verification status |
| [Deferred ideas](reference/ideas.md) | Deferred `6xx` ideas, parked providers, and revisit conditions outside active waves |

Maintainers and coding agents use these specifications as source truth:

| Page | Answers |
|---|---|
| [Contract](reference/contract.md) | Wire protocol and agent contract, with one page per section |
| [Core spec](reference/core-spec.md) | Specs of the core commands |
| [Architecture](reference/architecture.md) | Package layers, ownership map, and reserved names |
| [Developer preferences](reference/dev-preferences.md) | Prose limits, review flow, and release rules |
| [Rule indexes](reference/rules/README.md) | Which check enforces each rule |

[AGENTS.md](../AGENTS.md) and [RULES.md](../RULES.md) hold the session entry point and the repository rules.

## Project direction

| Page | Answers |
|---|---|
| [Business case](north-star/1-business-case.md) | Who needs Nicely, what it must do, and what remains outside its scope |
| [Vision](north-star/2-vision.md) | What success looks like for people and agents |
| [Principles](north-star/3-principles.md) | Which rules shape every design choice |
| [Decisions](north-star/decisions/INDEX.md) | Why each rule exists, with one record per decision |

## Glossary

The [glossary](glossary/README.md) defines the shared terms.

## Planning, tool graph, and QA

- [Rolling-wave plan](../plan/01-project.md) and [QA playbook](../plan/qa.md): active waves, success criteria, and verification runs
- [Tool graph](tool-graph/README.md): catalog of candidate and distilled tools with verified install chains
- [QA and UAT](qa/README.md): human acceptance protocol, fixtures, and UAT ledger

## Historical and frozen records

Read this folder for provenance only. Never take active rules from it.

- [Milestones](milestones/README.md): 16 frozen historical milestone records

## Place a page

Each page has one type, and its folder shows that type. Choose the type by what the reader needs:

| The reader needs to | Folder |
|---|---|
| Learn by doing | `tutorial/` |
| Complete a task | `how-to/` |
| Look up a fact, a rule, or how the system works | `reference/` |
| Understand project goals, principles, and decisions | `north-star/` |

- Keep the numbered project pages above together. Name other pages for their topic, without their type
- Link the page from the section of its type on this page, or from the parent page of its family
- Create `tutorial/` with its first page
- Keep this index as the only content page at the root of `docs/`
- Put a decision in `north-star/decisions/`, a term in `glossary/`, and a UAT record in `qa/`
- Put a [translated page](how-to/translations.md) in `translations/<language>/`, without a folder per type

Keep a short page at an old address only when a release needs it. [D089](north-star/decisions/D089-project-direction.md) records the layout change.
The [installation redirect](installation.md) keeps the address that released skills use.
