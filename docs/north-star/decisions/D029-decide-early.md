---
status: accepted
---

# D029 Decide early what is costly to change

## Context

Extension boundaries, translation, and shared configuration constrain earlier code.

## Decision

Decided 2026-10-05. Specify a rule before the code that it constrains if a later item would otherwise require a rewrite.

**Rejected.** Waiting until each rule's own item to decide it.

## Consequences

Implement it only when an item needs it.
