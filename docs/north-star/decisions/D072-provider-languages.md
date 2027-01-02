---
status: accepted
---

# D072 Write core in Go, and a provider in Go or in TypeScript with Effect

## Context

`media-library-cleaner` is already a TypeScript CLI on Effect 4.2.0.
A rewrite in Go adds risk and no value, the reason that D013 gives for keeping a worker in its language.
Alchemy writes its providers in TypeScript with Effect, so its method carries over without a translation.

## Decision

Decided 2026-12-05 by Pascal.
Core stays in Go.
A provider is written in Go with the SDK, or in TypeScript with [Effect](https://effect.website) v4.
The wire contract already permits any language, as [D040](D040-wire-contract.md) decides.

**Revises.** [D013](D013-go-everywhere.md): core and each Go provider keep the Go SDK.
A TypeScript provider follows the same wire contract through its own SDK.

**Rejected.** Any language for a provider, which no test kit proves, as D013 already rejects.

## Consequences

The first TypeScript provider brings the TypeScript SDK and test kit that it needs.
That provider is the `media-library-cleaner` pilot of [D073](D073-providers-in-the-repository.md).

This settles [COR-617](../../reference/ideas.md#core-ideas) and replaces the Go-only rule of [principle 8](../3-principles.md#8-core-is-written-in-go-and-a-provider-in-go-or-in-typescript-with-effect-v4).
