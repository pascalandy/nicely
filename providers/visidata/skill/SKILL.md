---
name: visidata
description: Read local tables or cells, replay column sorts, convert sheets between file formats, list options or profile a batch read.
---

# VisiData

Use local VisiData 3.5.1 without an account or payment. Configuration and plugins stay disabled.
Read CSV, TSV, PSV, USV, JSON, JSONL, JSONLA, fixed-width text (.fixed), TOML, LSV, rec or SQLite.
Use the filename extension to select the loader. An extensionless input means CSV.
Use a single rec block or one closed SQLite table with no views, BLOBs or nulls. SQLite reads and writes require sqlite3 3.55.0.
Keep LSV and rec fields in the same order in every record. Use one word per fixed-width field and avoid empty cells.
Use rectangular data with unique, nonempty headers and at least one data row.
Text must be UTF-8 without a BOM (except rec), tabs or line breaks inside cells.
The input and normalized CSV each have a 900,000-byte limit. Keep JSON flat with scalar values and no nulls.
Conversion uses text cells. JSON numbers and booleans become strings, and fixed-width padding can remain in the loaded text.

- Use `ncly visidata sheet` for the whole sheet as TSV
- Use `ncly visidata cell` for one value, counting columns and data rows from zero
- Use `ncly visidata replay` for sorted TSV. Start on column zero. Use one `go-right`, `go-left`, `sort-asc` or `sort-desc` per line in a VDX log of at most 4,096 bytes. Include a sort. Other commands can execute code, prompt, change data or access external resources, so only these four are accepted
- Use `ncly visidata options` to inspect names, current values, defaults and descriptions
- Use `ncly visidata export` to save CSV, TSV, PSV, USV, JSON, JSONL, JSONLA, Markdown (.md), Jira, HTML, fixed-width text, LSV, rec or SQLite. An extensionless destination means TSV. Use TSV when a separator or padding would change a cell
- Use `ncly visidata profile` to save Python CPU profiling data for a batch read

Check either write with `--dry-run` first. Replacement requires confirmation or `--force`.
