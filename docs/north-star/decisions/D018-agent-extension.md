---
status: accepted
---

# D018 Run agents through the `agent` extension

## Context

One owner keeps harness behavior consistent.

## Decision

Decided 2026-10-05, revised 2026-10-09. A first-party external extension owns `ncly agent run`.

**Scope update, 2026-10-17.** [M09](../../milestones/M09-agent-profiles.md) and [M10](../../milestones/M10-agent-run.md) deliver one trusted Codex task. [The spec](../../../providers/agent/spec.md) owns invocation, tools permission, cancellation, and depth. [XT-106](../../reference/ideas.md#deferred-work) defers other harnesses, profiles, and `headless` migration. [Transcript summary](../../reference/ideas.md#deferred-work) requires a verified tools-off path under [D028](D028-outside-text.md).

**Rejected.** A core agent service, Python-owned summary, and project-specific inference settings. The names "infer", "chat", and "prompt" obscure the task. "Harness" stays internal.

## Consequences

Model IDs belong in configuration because they change. CLI composition preserves the interface agents use. One task first proves run records.
