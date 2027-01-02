---
status: accepted
---

# D015 Target macOS and Linux with the same paths

## Context

Shared paths simplify Pascal's move toward Linux.

## Decision

Decided 2026-10-05. Support macOS and Linux, with Omarchy as the reference Linux. Both use [XDG paths](../../reference/contract/configuration.md) under `nicely`. Homebrew builds macOS releases from source through `pascalandy/homebrew-tap`; Linux uses GitHub archives. [COR-105](../../../plan/waves/W30-aur-package.md) tracks publication of `ncly-bin` after the AUR account and release key are ready.

**Rejected.** Paid signing and notarization, a cask that strips quarantine with `xattr`, and GoReleaser's deprecated `brews` section.

## Consequences

A local Homebrew build avoids Gatekeeper and an Apple Developer account, and Homebrew generates completions.
