---
status: accepted
---

# D009 Ask in a terminal, fail elsewhere

## Context

Forms guide beginners without blocking agents.

## Decision

Decided 2026-10-05. Ask for missing values in interactive mode and exit 2 otherwise. After a form, print the equivalent command after `Next time:`. [Modes](../../reference/contract/modes.md) defines when to ask.

## Consequences

A pseudo-terminal alone does not prove a human is present, so `CI` and `NCLY_NO_INPUT` also disable prompts.
