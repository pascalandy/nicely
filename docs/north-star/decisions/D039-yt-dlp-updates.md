---
status: accepted
---

# D039 Let yt-dlp update without a release

## Context

YouTube fixes must reach users without an `ncly` release. Pascal uses Arc for YouTube.

## Decision

Decided 2026-10-07. Declare a minimum `yt-dlp` version and run with `--upgrade-package yt-dlp`. Keep other dependencies pinned.

**Rejected.** Exact pins delay fixes. A `yt-dlp` executable on `PATH` cannot receive the in-process Arc adapter.

## Consequences

The Arc adapter checks its target function, falling back to anonymous access with a warning if absent.
