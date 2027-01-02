---
name: beancount
description: Check a plain-text ledger, align amounts, generate sample accounts or investigate transactions and missing account openings.
---

# Beancount

Access is local and open, with no account, API key, or payment required.
Use only trusted ledgers. Includes can read other files and plugins can execute Python.
Run `ncly describe beancount <command> --json` for flags, result schemas, and declared error codes.

- Use `check` before relying on balances. Inspect `valid` and `diagnostics` even when the command succeeds
- Use `context` to see balances around an entry and `linked` to follow a link, tag or line
- Use `region` for balances across a range of lines and `missing-open` to find accounts that need opening directives
- Use `directories` to compare capitalized subfolders with accounts. Inspect `report` even on success, where zero lines means no unmatched folder
- Use `format` for a separate aligned copy. Formatting does not validate the ledger
- Use `example` for fictional test data with an explicit seed and date range

If `format` or `example` returns `BEANCOUNT_OUTPUT_CONFLICT`, inspect the destination before retrying. Even with `--force`, a concurrent write can stop publication.

Line numbers start at 1 and must exist in the named file. Context and numeric linked searches use the entry at or before that line. Region includes both endpoints and selects transactions by their header line. For example, 3:3 selects a transaction starting on line 3, while 4:5 skips it even if its postings occupy those lines.

Reports run `bean-check` first. Unknown accounts, unbalanced transactions, and failed balance assertions still allow investigation. Other diagnostics stop the report because the ledger may be incomplete. Run `check` to see all findings.
