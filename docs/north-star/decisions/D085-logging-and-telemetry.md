---
status: accepted
---

# D085 Add local structured logging and opt-out pseudonymous telemetry

## Context

### Why

As Nicely scales to many official and custom providers operated by agents and humans, local diagnostics and anonymous usage signals become necessary.

## Decision

Decided 2026-12-10 by Pascal.
Nicely adds two decoupled observability channels without adding any external Go dependency to `go.mod`.

1. **Local structured log (`log`).** Core records structured invocation metadata under `$XDG_STATE_HOME/nicely/logs/history.jsonl` with two-file 1 MB size rotation. Commands `ncly log recent`, `ncly log report`, and `ncly log clear` inspect failures and build scrubbed GitHub issue bundles.
2. **Outbound pseudonymous telemetry (`telemetry`).** Core queues allowlisted, closed-enum invocation events under `$XDG_STATE_HOME/nicely/telemetry/spool/` using atomic writes. A short-lived detached flusher (`ncly-telemetry-flush`, max 4 s) posts plain JSON batches through an auditable Cloudflare Worker in `infra/telemetry/` to PostHog Cloud US. Commands `ncly telemetry status`, `ncly telemetry inspect`, and `ncly telemetry reset-id` expose full control.

## Controls, precedence, and privacy

- `NCLY_NO_LOG` and `NCLY_NO_TELEMETRY` are flagless switches under [D066](D066-refuse-unreadable-variables.md). Value `1` disables the channel, and unset, empty, or `0` leaves the switch off. Any other value fails closed OFF and exits 2 with `USAGE_INVALID`.
- `DO_NOT_TRACK` disables outbound telemetry only and never exits 2. Truthy values `1`, `true`, `yes`, `on`, and `y` (case-insensitive) disable telemetry, widening consoledonottrack.com to match T3 Code.
- Telemetry precedence is `DO_NOT_TRACK`, `NCLY_NO_TELEMETRY`, invalid config, CI or dev-build auto-off, `config.local.toml`, `config.toml`, `notice-pending`, then default `true`.
- While `telemetry/notice_shown` is absent and config does not enable telemetry, telemetry stays in `notice-pending`. In `notice-pending`, core neither queues nor flushes events.
- The first interactive TTY invocation prints a short stderr notice and writes `telemetry/notice_shown`. Telemetry activates on subsequent invocations, giving users an opt-out window before any event queues.
- Custom providers and unrecognized commands fail closed on export and in telemetry. Non-core error and warning codes collapse to `CUSTOM_ERROR` and `CUSTOM_WARNING`, defined in [Observability](../../reference/contract/observability.md).
- Neither channel records API keys, keychain values, raw payloads, flag values, positional arguments, or free-text stderr excerpts.

## State deletion outside COR-629

Nicely-authored internal state under `$XDG_STATE_HOME/nicely/{logs,telemetry}` is not a user file under [Principles](../3-principles.md) or [COR-629](../../reference/ideas.md#core-ideas).
Therefore `ncly log clear` and `ncly telemetry reset-id` unlink those state files directly.
Both commands still require `--dry-run` support and either `--force` or `[y/N]` terminal confirmation.

## Rolling-wave planning convergence

Active planning converged into Rolling Wave Planning under `plan/` starting at `W26`, after frozen history in `docs/milestones/`.
Waves from `W28` hold the other roadmap items, with their status in [the plan](../../../plan/01-project.md). The `W8xx` band (`W801`) holds deferred ideas.
On 2026-12-18, the legacy 62-file `docs/backlog/` folder and `just next` were retired into [docs/reference/ideas.md](../../reference/ideas.md), and GitHub milestones remain retired.
`tools/cmd/plan/limits.go` skips `plan/`, and `tools/cmd/plan/docs.go` runs link checks only on `plan/`.
`scripts/check.sh` includes `plan/` Markdown and JSON files in its docs fast path.

## Revises

- [D014](D014-public-from-day-one.md), [README.md](../../../README.md), and [Vision](../2-vision.md): Nicely adds opt-out pseudonymous product telemetry before v1.0.0, with transparent user controls and public Worker source.
- [Vision](../2-vision.md) and [Programs that ncly runs](../../reference/contract/programs-that-ncly-runs.md): core may spawn one bounded, short-lived opportunistic flusher (`ncly-telemetry-flush`, max 4 s). It is never a daemon or scheduler.
- [Global flags](../../reference/contract/global-flags.md): `--dry-run` changes no user file, config, key, grant, or persistent run record. Observability state under `$XDG_STATE_HOME/nicely/{logs,telemetry}` is exempt when enabled.
- [D065](D065-backlog-items.md): converges active planning into `plan/` Rolling Wave Planning and retires GitHub milestones. Deferred ideas live in [docs/reference/ideas.md](../../reference/ideas.md).

## Rejected

- Sending telemetry before showing a first-run notice, or enabling telemetry in CI and dev builds.
- Blocking local logging on [COR-629](../../reference/ideas.md#core-ideas) or adding external Go dependencies to `go.mod`.
- Recording arbitrary provider slugs, command paths, or free-text stderr in outbound telemetry.

## Consequences

Separating `log` from `telemetry` lets privacy-conscious users debug locally and share scrubbed issue reports while keeping remote telemetry completely off.
