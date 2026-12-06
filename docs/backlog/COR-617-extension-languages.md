---
id: COR-617
core: "Other extension languages"
state: "Idea. D072 settles the languages: Go, or TypeScript with Effect v4. Revisit with the media-library-cleaner pilot of D073"
---

# COR-617 Other extension languages

A provider written in TypeScript with Effect v4, with an SDK and a test kit of its own. The wire contract already permits it, as [D040](../north-star/decisions/D040-wire-contract.md) decides.
[D072](../north-star/decisions/D072-provider-languages.md) settles the choice: core stays in Go, and a provider is written in Go or in TypeScript with Effect v4.
The first TypeScript provider, the `media-library-cleaner` pilot of [D073](../north-star/decisions/D073-providers-in-the-repository.md), brings that SDK and that test kit.
No other language is planned.
