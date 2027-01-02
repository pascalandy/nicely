---
status: accepted
---

# D006 Serve agents through the CLI itself

## Context

A shell command is the one interface every harness shares, so Nicely stays independent of any single agent.

## Decision

Decided 2026-10-05. Agents operate `ncly` through the shell. `ncly` launches agents through their own non-interactive modes.

**Rejected.** Limiting Nicely to Claude.

## Consequences

Nicely uses no agent SDK.
