---
name: sqlite
description: Query, change, export, import, back up, repair, or inspect a local SQLite database file, and pack files in a SQLite archive.
---

# sqlite

The provider needs `sqlite3` 3.54.1 or later, and no account. On macOS, `brew install sqlite` keeps `sqlite3` out of `PATH`. Add the `bin` folder of that formula to `PATH`.

## Read

- Start with `ncly sqlite tables` and `ncly sqlite schema`, then `ncly sqlite query`. Queries open the database read-only
- Bind outside values with `--param name=value`, never inside the SQL text. A number binds as a number, and anything else as text
- Add a `LIMIT`: an answer over 8 MB fails. Use `ncly sqlite export` for large results
- A REAL value shows at most 16 digits
- A text with a NUL character is refused, because `sqlite3` cuts it there. Select `hex(column)` instead
- A BLOB appears as text with one character per byte. Select `hex(column)` for exact bytes
- Use `explain` and `advise` for a slow query, `lint` for foreign keys without an index, and `usage` for a large file
- Use `check` for damage, and `hash` to compare the content of two databases

## Change

- `execute` and `restore` change the database in place, and need `--force`. Run `backup` first, because neither has an undo
- Each change runs on a private copy first. A failure there, or a damaged copy, leaves the database unchanged
- A script of `execute` or `changeset` holds SQL only. Every dot-command and every line that starts with `#` is refused
- `execute` cannot edit `sqlite_schema`, as in plain `sqlite3`
- `execute` wraps the SQL in one transaction. For `VACUUM`, pass `--sql VACUUM --no-transaction` alone. Also pass `--no-transaction` for a script with its own `BEGIN`
- `import` adds rows, also when you repeat it. It creates a missing database or table, and takes the column names from the first line
- For a table that exists, `import` loads the first line as data. Pass `--skip 1` when it holds column names

## Copy and repair

- `backup` copies a database that other programs use. `clone` writes each row again, and leaves out the statistics of `ANALYZE`
- `dump` and `clone` refuse values that `sqlite3` cannot copy exactly. Then use `backup`, or `recover` for a script with every digit
- `dump` writes a SQL script, and `build` makes a database from one
- `recover` saves the rows that a damaged database still holds. Rows can be missing, so compare the counts
- `changeset` saves the row changes of a script, and leaves the database unchanged
- `hexdump` writes a small database as text for a bug report

## Archives

- `archive create`, `list`, `extract`, `add`, and `remove` work on a SQLite archive. `extract` takes one file per call
- `add` and `remove` change the archive in place, and need `--force`

SQL of the caller never reaches another file: `ATTACH`, file functions, extensions, and dot-commands with effects are refused.
