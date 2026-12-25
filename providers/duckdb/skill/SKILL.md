---
name: duckdb
description: Query CSV, JSON, and Parquet files with SQL, convert between these formats, and query, change, load, dump, or inspect a local DuckDB database.
---

# duckdb

The provider needs `duckdb` 2.0.1 or later, and no account.

## Read

- For data files without a database, pass `:memory:` and name each file with `--file`. The SQL then reads it by its path, such as `FROM 'sales.csv'`
- For a database, start with `ncly duckdb tables` and `ncly duckdb schema`, then `ncly duckdb query`. Queries open the database read-only
- With `--file`, the SQL must be one statement that only reads: `SELECT`, `SUMMARIZE`, or `DESCRIBE`
- DuckDB guesses the layout of a CSV file. It can leave out lines, such as a title or a line that starts with `#`. The answer then has a warning
- It reads `03/04/2026` as 3 April. It rounds a number with more than 38 digits. Set the types with `read_csv` when that matters
- Use `SUMMARIZE` for the statistics of each column, `DESCRIBE` for the types, and `EXPLAIN (FORMAT json)` for a plan
- Add a `LIMIT`: an answer over 8 MB fails. Use `ncly duckdb export` for large results
- A `DECIMAL` or `HUGEINT` value appears as text, so no digit is lost. `NaN` and `Infinity` appear as text too
- Use `manual` for the signatures and examples of a SQL function
- `indexes` lists each index with its table

## Convert and load

- `export` writes CSV, tabs, JSON, JSON lines, Markdown, HTML, or Parquet. Use it with `:memory:` and `--file` to convert a data file
- `import` adds rows to a table, also when you repeat it. It creates a missing database or table
- `import` matches columns by their order, not by their names. One bad row stops the whole import
- `import` refuses a CSV file when DuckDB would leave out one of its lines
- `tabs` and `markdown` cannot hold a line break in a value. Use `csv` or `json` for such text
- `export` renames the second of two columns with one name, such as `id_1`

## Change

- `execute` changes the database in place, and needs `--force`. It has no undo, so copy the file first
- Each change runs on a private copy first, then in one transaction. A failure leaves the database unchanged
- Do not put `BEGIN` or `COMMIT` in the SQL of `execute`

## Dump

- A script loses a carriage return before a line break in a text
- `dump` writes a SQL script, and `build` makes a database from one
- `duckdb` cannot dump every database, such as one with a sequence or a `NaN`. The command refuses these instead of writing a broken script
- Each dump loads once more as a check, so a table with many rows takes minutes. Export such a table to Parquet instead
- With `--like`, a dump leaves out the indexes

SQL of the caller never reaches the network, an extension, or a file that `--file` does not name. One program at a time can write to a database, and none can read it meanwhile.

The provider has no command to format SQL, and none to serve or join a remote database.
