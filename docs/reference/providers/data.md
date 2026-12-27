# Data and calculation providers

Which data and calculation providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `duckdb` | external | `duckdb` | none | none | Query data files and DuckDB databases, and change, load, dump, and export them | Distilled; verified with `just distill verify` |
| `gnuplot` | external | `gnuplot` | none | none | Plot functions, tables and surfaces, fit models, summarize data, load and save scripts, and render files | Distilled; verified with `just distill verify` |
| `jq` | external | `jq` | none | none | Query, transform, build, and check local JSON files with jq filters | Distilled; verified with `just distill verify` |
| `miller` | external | `mlr` | none | none | Convert, filter, sort, join, reshape, and summarize CSV, TSV, JSON, and other record files with Miller | Distilled; verified with `just distill verify` |
| `qalculate` | external | `qalc` | none | none | Calculate, convert units and number bases, solve equations, and look up functions, units, and constants | Distilled; verified with `just distill verify` |
| `sqlite` | external | `sqlite3` | none | none | Query, change, export, import, copy, repair, and inspect SQLite databases and archives | Distilled; verified with `just distill verify` |
| `yq` | external | `yq` | none | none | Query, change, convert, and check YAML, TOML, XML, CSV, INI, and other local data files | Distilled; verified with `just distill verify` |
