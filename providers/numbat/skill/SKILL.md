---
name: numbat
description: Evaluate scientific expressions, convert physical units, run Numbat scripts, or inspect the default configuration.
---

Use Numbat locally without an account, key, or payment.

- Use `numbat evaluate` for a calculation or a sequence that shares definitions
- Use `numbat run` for a trusted local script with optional arguments
- Use `numbat defaults` to read the generated TOML without changing your configuration

Calculations skip user initialization and disable exchange rate downloads.
Read `output` for units or multiple lines. `number` parses a single finite numeric line at the displayed precision, including printed text. For example, 1/3 yields 0.333333.
In scripts, `args()` includes interpreter options and the script path before your arguments. Read the last entries for the values you supplied.
