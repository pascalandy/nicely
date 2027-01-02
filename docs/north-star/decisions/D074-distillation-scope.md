---
status: accepted
---

# D074 Distill CLIs and HTTP APIs first

## Context

The two pilots of [D073](D073-providers-in-the-repository.md) are one CLI and one HTTP API.
Each later kind waits until a provider needs it.

## Decision

Decided 2026-12-05 by Pascal.
Version 1 of the `nicely-provider` skill distills two kinds of tool:

- A CLI
- An HTTP API

**Rejected.** Every kind of tool in version 1, before a pilot proves the method.

## Consequences

An HTTP API without an OpenAPI document gets one, written from its docs for every documented operation.
Version 2 adds MCP servers.
Computer use comes later, with no version chosen.
