# Documentation

Which document should you read for your task?

## Using Nicely

Each user and contributor guide keeps one Diataxis mode.

| Mode | Document | Answers |
|---|---|---|
| How-to | [Install Nicely](installation.md) | How to install `ncly`, shell completions, and providers on macOS or Linux |
| How-to | [Manage keys and grants](keys.md) | How to store API keys, grant them to providers, or pass them through `fnox exec` |
| How-to | [Add an official provider](official-provider.md) | How to propose or distill an official provider with `distill-a-provider` and `just distill` |
| Reference | [Commands and skills](commands.md) | Core commands, global flags, bundled skills, and cancellation limits |
| Reference | [First-party providers](providers.md) | Every provider in `providers/`, its required programs and keys, and its verification status |
| Reference | [Translation glossary](i18n/README.md) | How Nicely text is translated, shared catalog rules, and per-language style guides |
| Reference | [Deferred ideas](ideas.md) | Deferred `6xx` ideas, parked providers, and revisit conditions outside active waves |
| Explanation | [How Nicely works](how-nicely-works.md) | Why Nicely pairs a minimal core with external providers, shared contracts, and layered checks |

## Engineering specs and agent routing

Maintainers and coding agents use these specifications as source truth.

- [AGENTS.md](../AGENTS.md) and [RULES.md](../RULES.md): session entry point and repository rules
- [Vision](north-star/vision.md) and [Principles](north-star/principles.md): product scope and design rules
- [Architecture](north-star/architecture.md): package layers, ownership map, and reserved names
- [Contract](north-star/contract.md) and [Core spec](north-star/core-spec.md): wire protocol, agent contract, and core command specs
- [Decisions](north-star/decisions/README.md), [Glossary](north-star/glossary/README.md), and [Rule indexes](north-star/rules/README.md): ADRs, shared terms, and check coverage
- [Developer preferences](north-star/dev-preferences.md): prose limits, review flow, and release rules

## Planning, tool graph, and QA

- [Rolling-wave plan](../plan/01-project.md) and [QA playbook](../plan/qa.md): active waves, success criteria, and verification runs
- [Tool graph](tool-graph/README.md): catalog of candidate and distilled tools with verified install chains
- [QA and UAT](qa/README.md): human acceptance protocol, fixtures, and UAT ledger

## Historical and frozen records

Read this folder for provenance only. Never take active rules from it.

- [Milestones](milestones/README.md): 16 frozen historical milestone records
