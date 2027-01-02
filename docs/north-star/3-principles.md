---
status: draft
---

# Nicely principles

These rules shape every design choice in Nicely. Each principle links to its decisions. Principle 10 has no decision yet.

## 1. Domain first

Use one verb per action across domains. [Usage](../reference/contract/usage.md) defines the grammar, help, and standalone commands such as `ncly doctor`. [D071](decisions/D071-tool-named-providers.md) puts the provider's name first when the contract changes. A script that joins Nicely is reshaped into this grammar, whatever its interface was before. ([D003](decisions/D003-domain-first.md))

## 2. One implementation, two faces

A form helps a person supply missing values. A machine caller must never wait for a prompt. Both [modes](../reference/contract/modes.md) produce the same result for the same inputs. ([D009](decisions/D009-ask-in-a-terminal.md))

## 3. A stable agent contract

Machine identifiers stay in English. An agent acts on codes, exit codes, and the next command as words, never on translated text. [Compatibility](../reference/contract/compatibility.md) protects JSON types, units, values, and meanings as well as key names, and defines how versions evolve. ([D007](decisions/D007-stable-agent-contract.md), [D027](decisions/D027-json-answer.md), [D053](decisions/D053-next-command.md))

## 4. Safe by default

Every writing command shares preparation with `--dry-run`. Overwriting or deleting needs `--force` or a yes in the terminal.

The first command that deletes a user file must send it to the OS trash through the SDK. [COR-629](../reference/ideas.md#core-ideas) records this condition. [D088](decisions/D088-trash-cli-exception.md) makes one exception, for `trashcli put`.

[Retry safety](../reference/contract/retry-safety.md) covers all effects, including free writes. A named run replays verified results. While the run record exists, the [run ID rules](../reference/contract/run-ids.md) forbid another charge when the first outcome is uncertain. Outside text reaches an agent only with its tools turned off. A check after execution can detect a write but cannot prevent it. ([D008](decisions/D008-one-confirmation-flag.md), [D028](decisions/D028-outside-text.md), [D034](decisions/D034-shared-preparation.md), [D052](decisions/D052-caller-run-ids.md))

## 5. Keys stay with the human

Keys live in the OS keychain or in environment variables, never in flags, config files, the repository, or the binary. For a missing key, the agent relays the hint and the human handles [login](../how-to/keys.md). A key reaches a provider only after a human grants it. ([D010](decisions/D010-keychain-or-environment.md), [D030](decisions/D030-trusted-extensions.md), [D058](decisions/D058-grants-by-path.md))

## 6. Check everything, and install only with consent

`ncly doctor` checks tools and keys, and never installs anything. A failed check gives a remedy, such as the install command for a missing tool. An agent runs an install command that needs no sudo, once the end user agrees. Sudo, a key grant, and a login stay with the human. ([D011](decisions/D011-local-checks.md), revised by [D078](decisions/D078-install-with-consent.md))

## 7. The docs speak several languages, and `ncly` speaks English

Four pages have [translations](../how-to/translations.md). Core and each provider still keep their text in message catalogs, never in code. A pseudo-locale exposes text outside them. Providers receive the language in `NCLY_LANG`, so a custom provider can translate its own text. ([D012](decisions/D012-translatable-from-day-one.md), [D086](decisions/D086-translate-the-docs.md))

## 8. Core is written in Go, and a provider in Go or in TypeScript with Effect v4

A Go provider uses the SDK. A TypeScript provider uses its own SDK, which the first TypeScript pilot brings. Nicely's own code may embed a Python program while it moves to Go. That program talks to Go in JSON only, and Go renders and translates everything a human sees. A user's script that a provider wraps is a worker, which keeps its own language. ([D001](decisions/D001-go-cobra-charm.md), [D013](decisions/D013-go-everywhere.md), [D072](decisions/D072-provider-languages.md))

## 9. Same paths on every machine

Use the same [XDG paths](../reference/contract/configuration.md) under `nicely` for config, data, state, and cache on macOS and Linux. The shared config describes the setup the user wants and can travel between machines. The local config holds what belongs to one machine. ([D015](decisions/D015-macos-and-linux.md), [D023](decisions/D023-shared-and-local-config.md))

## 10. Import Go, wrap the rest, credit both

Nicely imports Go libraries and wraps other tools, such as `ffmpeg`. Once `sdk/wrap` supports tool credit, the help of each wrapping command names the tool. [COR-631](../reference/ideas.md#core-ideas) revisits this with the next wrapping command. Every release ships the license notices of its dependencies.

## 11. Build what your card needs, and decide early what is costly to change

Write a rule before the item that codes it when a later item would otherwise force a rewrite. ([D029](decisions/D029-decide-early.md), [D042](decisions/D042-milestones-and-cards.md))

## 12. Compose through the CLI

A provider uses another provider through `ncly <domain> ... --json`, the interface that agents use, never through its code. Every new provider therefore adds a command that agents and other providers can use at once. ([D040](decisions/D040-wire-contract.md))

## 13. Providers add, never change

A provider adds commands and never replaces one or changes how another command behaves. Shared behavior keeps its owner in the [code map](../reference/architecture.md#code-map). Each provider owns the steps beneath its root. The [current contract](../reference/contract/provider-identity.md) still supports shared domains. [D071](decisions/D071-tool-named-providers.md) retires that design. Nicely has no hooks. [COR-615](../reference/ideas.md#core-ideas) records the deferred work. ([D044](decisions/D044-additive-extensions.md), [D064](decisions/D064-shared-domains.md))

## 14. No buttons

A human answers Nicely from the keyboard and never picks a button, such as Yes or No. A person types the answer to a [confirmation prompt](../reference/contract/modes.md). The question and its answer stay on screen. ([D059](decisions/D059-no-buttons.md))

## 15. A crafted look for humans, the same text for agents

The planned config lets a person select a terminal look. In every look, an agent gets the same plain text in a pipe and the same JSON under `--json`. ([D080](decisions/D080-looks-and-themes.md))
