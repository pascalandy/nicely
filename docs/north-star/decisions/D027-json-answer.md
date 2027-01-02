---
status: accepted
---

# D027 Answer in one JSON line with `ok` and `errors`

## Context

`errors` follows Pascal's script-output convention. `ok` survives merged streams, and one line permits `tail -n1 | jq`.

## Decision

Decided 2026-10-05. With `--json`, use one JSON object on one line with `ok` and, on failure, `errors`. [Output](../../reference/contract/output.md) defines exceptions, report streams, batch results, and leading-error order.

**Rejected.** Flat or singular errors without `ok`, JSON by default, and reports on stderr. The first observed failure cannot authorize a whole-batch retry.

## Consequences

Reports stay on stdout even when checks fail, as established report CLIs do. A batch keeps item causes separate from the overall retry verdict.
