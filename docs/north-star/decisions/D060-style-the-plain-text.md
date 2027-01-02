---
status: accepted
---

# D060 Style the text that a pipe gets, and let the terminal wrap it

## Context

One layout needs one translation and test.

## Decision

Decided 2026-10-16. Revised 2026-12-07 by [D080](D080-looks-and-themes.md), which allows a theme with fixed colors. With the `terminal` theme, this rule still holds for `quiet`, and for `rich` while it changes only color and weight. Style the same text that pipes receive, with 16 ANSI colors and weight only. Let the terminal wrap lines. [Output](../../reference/contract/output.md) owns exceptions and non-color meaning.

**Rejected.** Separate terminal layouts, column wrapping that breaks paths, and fixed 256-color or true-color palettes that can fail on light themes.

## Consequences

Terminal wrapping preserves copyable paths and commands. ANSI colors follow the user's theme.
