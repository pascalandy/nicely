---
status: accepted
---

# D049 Pass an extension its validated call in one canonical form

## Context

Extensions need not reimplement mixed shorthands, global precedence, or quoting.

## Decision

Decided 2026-10-10, revised 2026-10-12. Core validates and normalizes extension arguments under [Dispatch](../../reference/contract/dispatch.md). Resolved global flags travel through environment variables; `--dry-run` and `--run-id` travel as arguments.

**Rejected.** Unchanged caller arguments duplicate parsing. JSON on stdin would occupy the extension's input.

[D064](D064-shared-domains.md) revised this rule for shared domains. [D071](D071-tool-named-providers.md) retires that design.

## Consequences

Unlike Git, Nicely already parses the call, so a shell extension can consume the simpler form.
