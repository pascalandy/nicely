# Data and calculation providers

Which data and calculation providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `beancount` | external | `bean-check`, `bean-doctor`, `bean-example`, `bean-format` | none | none | Check and format ledgers, generate examples and inspect transactions and missing account openings. Compare document folders with accounts | Distilled; verified with `just distill verify` |
| `csvkit` | external | `csvclean`, `csvcut`, `csvformat`, `csvgrep`, `csvjoin`, `csvjson`, `csvlook`, `csvsort`, `csvsql`, `csvstack`, `csvstat`, `in2csv`, `sql2csv` | none | none | Clean, join, convert and analyze local tabular data | Distilled; verified with `just distill verify` |
| `daff` | external | `daff` | none | none | Compare, patch, merge, render, trim and convert tables | Distilled |
| `dateutils` | external | `dateadd` | none | none | Add durations to a date or time, a list of dates, a list of durations, or dates inside a text | Distilled; verified with `just distill verify` |
| `duckdb` | external | `duckdb` | none | none | Query data files and DuckDB databases, and change, load, dump, and export them | Distilled; verified with `just distill verify` |
| `hledger` | external | `hledger` | none | none | Check journals, import transactions and report balances and investment returns | Distilled; verified with `just distill verify` |
| `jq` | external | `jq` | none | none | Query, transform, build, and check local JSON files with jq filters | Distilled; verified with `just distill verify` |
| `khard` | external | `khard` | none | none | Search address books, work with vCards and move or remove contacts in new book copies | Distilled; verified with `just distill verify` |
| `miller` | external | `mlr` | none | none | Convert, filter, sort, join, reshape, and summarize CSV, TSV, JSON, and other record files with Miller | Distilled; verified with `just distill verify` |
| `numbat` | external | `numbat` | none | none | Evaluate scientific expressions, convert units, run Numbat scripts, and inspect default settings | Distilled; verified with `just distill verify` |
| `qalculate` | external | `qalc` | none | none | Calculate, convert units and number bases, solve equations, and look up functions, units, and constants | Distilled; verified with `just distill verify` |
| `qsv` | external | `qsv` | none | none | Query, clean, join, summarize, check, chart, and convert local CSV files | Distilled; verified with `just distill verify` |
| `sqlite` | external | `sqlite3` | none | none | Query, change, export, import, copy, repair, and inspect SQLite databases and archives | Distilled; verified with `just distill verify` |
| `sqliteutils` | external | `sqlite-utils` | none | none | Import records, query and maintain SQLite databases, manage full-text indexes and dump SQL | Distilled |
| `units` | external | `units` | none | none | Convert measurements, find compatible units and inspect or check the GNU Units database | Distilled; verified with `just distill verify` |
| `visidata` | external | `visidata` | `sqlite3`, `python3` | none | Read, sort, convert and profile local tables | Distilled; verified with `just distill verify` |
| `xlsx2csv` | external | `xlsx2csv` | none | none | Convert Excel worksheets to CSV | Distilled; verified with `just distill verify` |
| `yq` | external | `yq` | none | none | Query, change, convert, and check YAML, TOML, XML, CSV, INI, and other local data files | Distilled; verified with `just distill verify` |
