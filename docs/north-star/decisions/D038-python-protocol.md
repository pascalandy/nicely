---
status: accepted
---

# D038 Exchange acknowledged JSON Lines with the Python program

## Context

Recording the destination before reservation preserves ownership after interruption. An acknowledgement gates paid upload. This temporary Python boundary does not constrain future extensions.

## Decision

Decided 2026-10-07. Go and Python use versioned JSON Lines with a fixed plan and durable intent before acknowledgement. [Transcript's protocol](../../../providers/transcript/spec/protocol.md) owns the messages and sequence.

**Rejected.** One final JSON answer cannot persist intent before upload. Extra files or sockets duplicate the existing stdin and stdout connection.

## Consequences

**Cut.** On 2026-10-18, Pascal cut the recovery of a lost final message, and the `artifact` message with it. Such a loss leaves the step unknown, so a repeat refuses. [XT-102](../../reference/ideas.md#deferred-work) parks the recovery.
