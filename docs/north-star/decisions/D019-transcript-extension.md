---
status: accepted
---

# D019 Ship transcript as a first-party extension

## Context

Transcription is a domain task.

## Decision

Decided 2026-10-05, revised 2026-10-09. `transcript` is a first-party external extension.

**Scope update, 2026-10-17.** [M13](../../milestones/M13-transcript.md) delivers one explicit YouTube URL with a granted Deepgram key and no agent. [Its spec](../../../providers/transcript/spec.md) owns the workflow. [XT-102](../../reference/ideas.md#deferred-work) defers Zoom and [summary](../../reference/ideas.md#deferred-work).

**Rejected.** `ncly video transcribe`, because transcription is not inherently a video operation.

## Consequences

Its service key makes a simpler everyday tool a better first experience. The domain can accept future audio sources.
