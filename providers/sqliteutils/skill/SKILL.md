---
name: sqliteutils
description: Query SQLite, import files, change tables and indexes, search text, maintain databases and dump SQL locally.
---

# SQLite utilities

Use a host and provider SDK that support manifest format 2. Older hosts reject this provider. The CLI contract remains at version 1.
For insert, upsert and bulk, only enabled switches count toward each group limit. The last value wins, so `--csv --tsv=false` selects CSV.

Open access. No account or payment. Use a closed standalone SQLite database. Keep a backup before changing structure. Dry runs rehearse the entire operation. Existing databases require confirmation. Create and save require unused paths.

Existing table, view, index and column names match without regard to ASCII case. Accents and non-ASCII case remain distinct. New names keep their spelling.

Every write checks the private copy for lost indexes, triggers and foreign keys, broken views and search tables, and new foreign key violations. Existing failures can remain. Only four commands can remove these objects. `drop-index` and `drop-view` remove the named index or view. `disable-fts` removes the search table. `drop-table` removes the table's own indexes, triggers and outbound constraints. Rename a column separately from making it the primary key.

Writes rebuild and check existing external-content FTS4 and FTS5 indexes on the private copy, including during dry runs. The result reports their count in `search_indexes_rebuilt` when positive. If a rebuild or check fails, the command names the index and leaves the original file unchanged.

Use a single SELECT, VALUES or WITH query for reads. Bind each named value with a separate --param name=value. Use separate operands for column and type pairs or foreign key groups. Names may contain spaces and accents. For memory queries use t1 for the first file and repeat --file for t2 and later tables. Pass binary files as separate operands. Save names its table data1.

Use UTF-8 with a header for CSV and TSV. JSON accepts an object or an array of objects. Nested values are stored as JSON text. Delimited columns start as text. Existing SQLite affinities can convert values and decimals can round. Prefer rows in JSON for NULL, empty strings and base64 BLOBs. Text formats use result. SQL dumps can lose embedded NULs and virtual table state. Use a database copy for backup.

Use rows or search for a page of results. Rows sends the limit and offset to SQLite. Search fetches the requested page plus the preceding matches. Each fetched result must fit in 8 MB. For large SQL scripts use `ncly sqlite dump app.db app.sql` with the sqlite provider. For large query results use `ncly sqlite export`. Execute reports rows_affected. Insert and upsert report table sizes before and after the operation. Bulk reports input_records because SQLite Utilities gives no affected row count for bulk. Transform, create-table and add-column return the staged columns with name, type, primary_key and required (the declared NOT NULL constraint).

For rows and search, an empty JSON page has zero rows and zero columns. CSV and TSV always include the known header and count its columns, even on an empty page. Table output escapes embedded tabs and line breaks.

- `query`, Read rows with SELECT, VALUES or WITH
- `execute`, Run a single data change on a private copy. The validated copy replaces the named database
- `memory`, Query CSV, TSV or JSON files in memory
- `save`, Build a new database from one CSV, TSV or JSON file
- `insert`, Add records from JSON, CSV, TSV or newline-delimited JSON
- `upsert`, Insert or update JSON, CSV, TSV or newline-delimited records by primary key
- `insert-files`, Store local files as BLOBs
- `bulk`, Apply one SQL change per JSON, CSV, TSV or newline-delimited record
- `rows`, Output all rows in the specified table
- `tables`, List the tables in the database
- `views`, List the views in the database
- `schema`, Read the SQL schema
- `indexes`, List index columns
- `triggers`, Show triggers configured in this database
- `analyze-tables`, Read saved column statistics for one table on a private copy
- `create-database`, Create a new empty database file
- `create-table`, Create a table with typed columns
- `create-view`, Create a view for the provided SELECT query
- `create-index`, Index one or more columns
- `transform`, Change columns or the primary key on a private copy. The validated copy replaces the named database
- `extract`, Extract one or more columns into a separate table
- `add-column`, Add a column to the specified table
- `add-foreign-key`, Add a foreign key to a table
- `add-foreign-keys`, Add several foreign keys
- `index-foreign-keys`, Ensure every foreign key column has an index on it
- `rename-table`, Rename this table
- `duplicate`, Copy a table and its rows
- `drop-table`, Drop the specified table
- `drop-view`, Drop the specified view
- `drop-index`, Drop an index by index name from the specified table
- `enable-fts`, Build a full-text index
- `populate-fts`, Re-populate full-text search for specific table
- `rebuild-fts`, Rebuild the full-text index for one table
- `disable-fts`, Disable full-text search for specific table
- `search`, Execute a full-text search against this table
- `enable-counts`, Maintain row counts with triggers
- `reset-counts`, Reset calculated counts in the _counts table
- `optimize`, Optimize full-text indexes and vacuum the database
- `analyze`, Refresh query planner statistics
- `vacuum`, Run VACUUM against the database
- `enable-wal`, Enable WAL for database files
- `disable-wal`, Disable WAL for database files
- `dump`, Read the database as SQL
