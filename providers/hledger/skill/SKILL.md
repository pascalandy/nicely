---
name: hledger
description: Check plain-text journals, compare accounts, report balances and returns, import transactions and generate closing entries.
---

# hledger

Use hledger 1.52.4 locally for free without an account. Supply standalone journal files without include directives.
Use run with comma-separated report names such as accounts,codes. Only reports that need the journal alone are accepted.
Import starts a fresh batch. Give it only transactions still to import. It writes a merged copy and leaves both inputs unchanged.
Catchup saves the latest dates separately. New takes a single checkpoint date and leaves the original checkpoint unchanged.
Use dry runs before writing. Review generated entries before incorporating them.

- `ncly hledger accounts` — List accounts
- `ncly hledger codes` — List transaction codes
- `ncly hledger commodities` — List commodity symbols
- `ncly hledger descriptions` — List source descriptions
- `ncly hledger files` — List journal files
- `ncly hledger notes` — List transaction notes
- `ncly hledger payees` — List payees
- `ncly hledger prices` — Show market prices
- `ncly hledger stats` — Summarize the journal
- `ncly hledger tags` — List tag names
- `ncly hledger print` — Print journal entries
- `ncly hledger aregister` — Show transactions for one account
- `ncly hledger register` — Show postings and running totals
- `ncly hledger balancesheet` — Report assets and liabilities
- `ncly hledger balancesheetequity` — Report assets, liabilities and equity
- `ncly hledger cashflow` — Report changes in liquid assets
- `ncly hledger incomestatement` — Report revenue and expenses
- `ncly hledger balance` — Calculate account balances
- `ncly hledger roi` — Calculate investment returns
- `ncly hledger activity` — Chart daily posting counts
- `ncly hledger close` — Generate a closing entry
- `ncly hledger rewrite` — Add postings to journal entries on stdout
- `ncly hledger check` — Validate journal entries
- `ncly hledger diff` — Compare one account in two journals
- `ncly hledger run` — Run a sequence of read-only reports
- `ncly hledger import` — Import entries from a second journal into a new copy
- `ncly hledger values` — List tag values
- `ncly hledger reverse` — Include reciprocal market prices
- `ncly hledger gain` — Calculate unrealized gains
- `ncly hledger budget` — Compare balances with budget goals
- `ncly hledger count` — Count postings by account
- `ncly hledger valuechange` — Report changes in market value
- `ncly hledger clopen` — Generate closing and opening entries
- `ncly hledger open` — Generate an opening entry
- `ncly hledger assign` — Generate balance assignments
- `ncly hledger assert` — Generate balance assertions
- `ncly hledger retain` — Transfer earnings to equity
- `ncly hledger catchup` — Save an import checkpoint for the journal
- `ncly hledger new` — Print entries after a checkpoint date
- `ncly hledger average` — Show running posting averages
- `ncly hledger related` — Show sibling postings for an account
- `ncly hledger match-transaction` — Find the closest transaction description
- `ncly hledger match-posting` — Find the closest posting description
- `ncly hledger patch` — Show a patch for added postings
- `ncly hledger cashflows` — Explain investment returns with cash flows
