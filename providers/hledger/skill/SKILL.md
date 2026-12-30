---
name: hledger
description: Check plain-text journals, compare accounts, report balances and returns, import transactions and generate closing entries.
---

# hledger

Use hledger 1.52.4 locally for free without an account. Supply standalone journal files without include directives.
Use run with comma-separated report names such as accounts,codes. Choose base reports that need only a journal, including close. Run variants such as average separately.
Import and catchup require at least one transaction in the new batch. Import starts a fresh batch. Give it only transactions still to import. It writes a merged copy and leaves both inputs unchanged.
Catchup saves the latest dates separately. New takes one date and treats one transaction on that date as already seen. It can repeat entries when several transactions share that date.
Use dry runs before writing. Review generated entries before incorporating them.
Run `ncly describe hledger <command> --json` for arguments, flags, result schemas, and error codes.

- Use `ncly hledger accounts` to list accounts
- Use `ncly hledger codes` to list transaction codes
- Use `ncly hledger commodities` to list commodity symbols
- Use `ncly hledger descriptions` to list source descriptions
- Use `ncly hledger files` to list journal files
- Use `ncly hledger notes` to list transaction notes
- Use `ncly hledger payees` to list payees
- Use `ncly hledger prices` to show market prices
- Use `ncly hledger stats` to summarize the journal
- Use `ncly hledger tags` to list tag names
- Use `ncly hledger print` to print journal entries
- Use `ncly hledger aregister` to show transactions for one account
- Use `ncly hledger register` to show postings and running totals
- Use `ncly hledger balancesheet` to report assets and liabilities
- Use `ncly hledger balancesheetequity` to report assets, liabilities and equity
- Use `ncly hledger cashflow` to report changes in liquid assets
- Use `ncly hledger incomestatement` to report revenue and expenses
- Use `ncly hledger balance` to calculate account balances
- Use `ncly hledger roi` to calculate investment returns
- Use `ncly hledger activity` to chart daily posting counts
- Use `ncly hledger close` to generate a closing entry
- Use `ncly hledger rewrite` to add postings to journal entries on stdout
- Use `ncly hledger check` to validate journal entries
- Use `ncly hledger diff` to compare one account in two journals
- Use `ncly hledger run` to run a sequence of read-only reports
- Use `ncly hledger import` to import entries from a second journal into a new copy
- Use `ncly hledger values` to list tag values
- Use `ncly hledger reverse` to include reciprocal market prices
- Use `ncly hledger gain` to calculate unrealized gains
- Use `ncly hledger budget` to compare balances with budget goals
- Use `ncly hledger count` to count postings by account
- Use `ncly hledger valuechange` to report changes in market value
- Use `ncly hledger clopen` to generate closing and opening entries
- Use `ncly hledger open` to generate an opening entry
- Use `ncly hledger assign` to generate balance assignments
- Use `ncly hledger assert` to generate balance assertions
- Use `ncly hledger retain` to transfer earnings to equity
- Use `ncly hledger catchup` to save an import checkpoint for the journal
- Use `ncly hledger new` to print entries after a checkpoint date
- Use `ncly hledger average` to show running posting averages
- Use `ncly hledger related` to show sibling postings for an account
- Use `ncly hledger match-transaction` to find the closest transaction description
- Use `ncly hledger match-posting` to find the closest posting description
- Use `ncly hledger patch` to show a patch for added postings
- Use `ncly hledger cashflows` to explain investment returns with cash flows
