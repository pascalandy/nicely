---
id: COR-642
core: "custom providers in the config folder"
state: "Idea from D083 of 2026-12-09. Tracked in the W8xx parking band as plan/waves/W801-custom-providers.md"
---

# COR-642 custom providers in the config folder

A user would keep a custom provider in `~/.config/nicely/providers/<name>/`, as [D083](../north-star/decisions/D083-official-and-custom-providers.md) decides.
`ncly` would find it on macOS and Linux, and no repository would hold it.

Today, `just install` builds only the official providers of `providers/`.
[Discovery](../north-star/contract/discovery.md) searches the `extensions/` folder of the data folder, then `PATH`.
Nothing reads `~/.config/nicely/providers/`.

The item needs a design first:

- Where the Go of a custom provider builds, and which version of the SDK it uses
- How install or discovery reads the folder, and what `ncly doctor` reports about it
- How the `nicely-provider` skill skips the tool graph and the `use-nicely` skill for a custom provider
- The prompt of a custom provider in `README.md`, which opens no pull request

## Later

A script provider: a manifest and scripts, with no code, which Nicely runs under the contract.
