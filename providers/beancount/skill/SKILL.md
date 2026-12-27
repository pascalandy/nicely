---
name: beancount
description: Check a plain-text ledger, align amounts, generate sample accounts or investigate transactions and missing account openings.
---

# Beancount

Use only trusted ledgers. Includes can read other files and plugins can execute Python.

- Use `check` before relying on balances. Inspect `valid` and `diagnostics` even when the command succeeds
- Use `context` to see balances around an entry and `linked` to follow a link, tag or line
- Use `region` for balances across a range of lines and `missing-open` to find accounts that need opening directives
- Use `format` for a separate aligned copy. Formatting does not validate the ledger
- Use `example` for fictional test data with an explicit seed and date range
