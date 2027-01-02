---
status: accepted
---

# D040 Serve extensions through a wire contract and a public Go SDK

## Context

Any language can use the interface that agents already use.

## Decision

Decided 2026-10-09. [Extensions](../../reference/contract/providers.md) communicate through manifests, environment, JSON answers, exit codes, and shared record files. They compose through the CLI. The public [Go SDK](../../reference/contract/sdk.md) implements the contract for core and extensions.

**Rejected.** Host RPC over stdio adds another protocol before a consumer needs it. Imports from core's `internal/` packages bind extensions to private implementation.

## Consequences

Shared mechanisms have one implementation.
