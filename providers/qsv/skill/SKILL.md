---
name: qsv
description: Query, clean, filter, sort, join, compare, split, summarize, validate, chart, and convert local CSV files, and read or write Excel, SPSS, Parquet, JSON, SQLite, and shapefile data.
---

# qsv

`qsv` 30.0.0 or newer is required. It needs no account, and this provider never uses the network.
Every command keeps its input files unchanged. A command that writes refuses an existing output without `--force` or a confirmation.

## Look at a file

- Start with `ncly qsv headers`, `ncly qsv count`, and `ncly qsv sniff`. Use `ncly qsv slice` to see some rows
- Use `ncly qsv stats` for the type and statistics of each column, and `ncly qsv frequency` for its most common values
- Use `ncly qsv validate csv` to check the form of a file. `ncly qsv fixlengths` and `ncly qsv input` repair an irregular one
- `ncly qsv sniff mime` tells the type of any file

## Ask a question or change data

**Warning:** Both `sqlp` and `sqlp export` infer column types before `SELECT`. This can change identifiers in the result.
With qsv 30.0.0, selecting column `v` with values `007` and `1e3` returns `7.0` and `1000.0`.
If exact spelling matters, compare the result with the unchanged input file.

- Use `ncly qsv sqlp` for a question in SQL. Each file is a table named after its file name. An answer holds at most 1 MB, so use `ncly qsv sqlp export` for a larger result
- Use `ncly qsv apply operations` to clean cells, `ncly qsv replace` for patterns, and `ncly qsv datefmt` for dates. `datefmt` leaves a text that is no date unchanged
- Use `ncly qsv luau map` or `ncly qsv luau filter` for logic that no other command covers
- Use `ncly qsv sort` and `ncly qsv dedup` for normal files, and `ncly qsv extsort` and `ncly qsv extdedup` for files larger than memory
- Use `ncly qsv join` or `ncly qsv joinp` to combine files by key, and `ncly qsv cat rowskey` to append files with different columns
- Use `ncly qsv pivotp` and `ncly qsv timebucketp` for totals per group or per period
- Use `ncly qsv diff` to compare two versions of a file. Its key must name one row. Give column names, or numbers that count from 0. The first column is the default

## Convert and draw

- Use `ncly qsv excel` to read a workbook, and `ncly qsv to xlsx` to write one. `ncly qsv excel sheets` lists the sheets
- Use `ncly qsv to parquet`, `ncly qsv to sqlite`, `ncly qsv json`, and `ncly qsv tojsonl` for other formats
- Use `ncly qsv viz smart` for a first dashboard, or another `viz` command for one chart. Each chart is one HTML page. This provider makes no image
- `ncly qsv viz choropleth` leaves a region empty when its code is unknown. `ncly qsv viz geokeys` finds the key that fits your own regions
- A page of `ncly qsv viz map` loads its street map from the network when someone opens it. `ncly qsv viz geo` does not

## Check the answer

- `ncly qsv validate data`, `ncly qsv sortcheck`, `ncly qsv blake3 check`, and `ncly qsv snappy check` succeed when the answer is no. Read `passed`, `sorted`, or `valid`
- A warning `QSV_NOTE` repeats what qsv said, such as rows that it skipped
- `ncly qsv synthesize` can copy real values into its rows. Do not treat the result as anonymous

## Be careful

- `ncly qsv foreach` runs a program for each row, with the values of the file. Read `ncly qsv foreach plan` first. A dry run does not start the programs
- A Luau script that writes a file or starts a program is refused, and so is a query with `COPY TO`. Run only templates that you trust
- `ncly qsv clean`, `ncly qsv cache clear`, and the other deletions need `--force`. Run them with `--dry-run` first
- `ncly qsv describegpt prepare` writes the prompts for a language model. Answer each phase yourself under the key `response`, then run `ncly qsv describegpt process`
- `ncly qsv describegpt forget` requires one result per selected phase. The `all` option requires dictionary, description and tags.
- A CSV file that ends inside a quoted text is refused, because it looks cut. `ncly qsv validate csv` reports it under `problem`
- Geocoding, `fetch`, and a PostgreSQL server are not available here, because they need a download or a server
