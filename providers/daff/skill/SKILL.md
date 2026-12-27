---
name: daff
description: Compare delimited tables, review changes as HTML, apply a table patch, merge edits, trim trailing empty cells or convert delimiters.
---

# Local tables

Free and offline. No account or key is needed. Use rectangular UTF-8 tables with a header, up to 4 MiB and 200,000 cells each. A header alone is valid. Blank lines are skipped.

Use CSV (comma), TSV (tab), SSV (semicolon) or PSV (pipe). The first line identifies the delimiter and the filename identifies single-column tables. Set `--input-format` when multiple delimiters fit. It applies to all inputs. Choose the output by extension or set `--output-format` for an extensionless name. HTML commands always write HTML. Read `input_format` and `output_format` in the answer. Mixed inputs report `mixed`.

- Use `diff` to save a compact comparison. Choose context for surrounding rows or columns, or all for the complete table. Repeat id to form a unique composite key and ignore to omit columns
- Read `different` with `comparison`. Exact compares parsed tables, projected drops ignored columns, and daff uses the reported changes for unordered, case, whitespace or numeric tolerance comparisons
- Use `patch` on the original table. When `round_trip` is true, the result passed the patch checks and matched the second table exactly, including row and column order. Otherwise, keep the comparison for review
- Use `html` for a visual comparison with the same matching options or `render` to read a saved comparison
- Use `merge` for two edits of one parent. Review marked cells when `conflicts` is positive. Counts compare the result with the parent
- Use `trim` for trailing empty rows and columns and `copy` for delimiter conversion

Counts follow daff row markers. A moved row alone is no cell edit. Keep a separate output path and dry-run before replacing any file.

A patch applies each displayed change. Unnamed rows and columns keep their values and relative order. New columns must be empty in hidden rows. Check `order_verified` before relying on the complete order. Partial or unordered comparisons may omit the information needed to establish it.
