---
name: csvkit
description: Clean, filter, sort, join and summarize CSV files, extract spreadsheets, create SQLite databases and export local queries.
---

# csvkit

Use csvkit 2.2.0 with local files. Use UTF-8 files with a header. A .tsv extension selects tabs. Other delimited inputs use commas. Use matching delimiters for both files of a join or stack. Convert other separators before use. Text is preserved by default. Use --infer for typed JSON, CSV queries or SQLite insertion. Sorting infers order only. Statistics infer values. Queries accept one SELECT without semicolons. Loaded CSV tables are named data.

Inline documents are limited to 8 MiB. Pass --output for larger results. Dry-run first and use --force only to replace an existing file. Checks return passed and diagnostics. Fixed-width schemas use one-based positions when the first start is 1 and zero-based positions otherwise. Workbook sheets are in index order. A chart sheet can appear in the names list alongside data sheets. Close database writers and checkpoint journals before export.

With --output, output names the saved document. Workbook files contain the ordered list of index, name and csv values. Without --output, sheets holds that list directly. The delimit command supports quote, quoting (0 through 5), escape, no-doublequote and terminator options. Run `ncly describe csvkit cut --json` to inspect exact flags and result schemas for a command.

- Use `ncly csvkit columns` to list column names and indices
- Use `ncly csvkit cut` to keep columns in the given order
- Use `ncly csvkit drop` to remove selected columns
- Use `ncly csvkit trim` to delete empty rows
- Use `ncly csvkit format` to convert CSV to tab-separated text
- Use `ncly csvkit asv` to separate records and fields with ASCII separators
- Use `ncly csvkit filter` to find rows containing a literal in a column
- Use `ncly csvkit regex` to find rows by regular expression
- Use `ncly csvkit match-file` to match values from a local list
- Use `ncly csvkit exclude` to keep rows without a literal match
- Use `ncly csvkit join` to join two tables by column using inner join
- Use `ncly csvkit left` to join two tables by column using left join
- Use `ncly csvkit right` to join two tables by column using right join
- Use `ncly csvkit outer` to join two tables by column using outer join
- Use `ncly csvkit stack` to append rows from another table
- Use `ncly csvkit group` to append rows with source filenames
- Use `ncly csvkit sort` to sort rows in ascending order
- Use `ncly csvkit reverse` to sort rows in descending order
- Use `ncly csvkit look` to render a Markdown table
- Use `ncly csvkit json` to convert rows to a JSON array
- Use `ncly csvkit keyed` to index JSON records by a column
- Use `ncly csvkit stream` to convert rows to newline-delimited JSON
- Use `ncly csvkit geojson` to make GeoJSON points from coordinate columns
- Use `ncly csvkit convert` to convert a local spreadsheet or data file to CSV
- Use `ncly csvkit sheets` to list workbook sheet names
- Use `ncly csvkit sheet` to extract a named sheet
- Use `ncly csvkit workbook` to extract all sheets as named CSV documents
- Use `ncly csvkit check` to check row widths and empty columns
- Use `ncly csvkit length` to check row widths
- Use `ncly csvkit empty` to check for empty columns
- Use `ncly csvkit normalize` to normalize header whitespace
- Use `ncly csvkit fill` to pad short rows
- Use `ncly csvkit merge` to combine short rows
- Use `ncly csvkit omit` to discard rows of the wrong width
- Use `ncly csvkit stats` to summarize columns as JSON
- Use `ncly csvkit report` to summarize columns as CSV
- Use `ncly csvkit count` to count rows
- Use `ncly csvkit type` to report type for one column
- Use `ncly csvkit nulls` to report whether nulls occur for one column
- Use `ncly csvkit non-nulls` to report non nulls for one column
- Use `ncly csvkit unique` to report distinct count for one column
- Use `ncly csvkit min` to report min for one column
- Use `ncly csvkit max` to report max for one column
- Use `ncly csvkit sum` to report sum for one column
- Use `ncly csvkit mean` to report mean for one column
- Use `ncly csvkit median` to report median for one column
- Use `ncly csvkit stdev` to report standard deviation for one column
- Use `ncly csvkit len` to report maximum length for one column
- Use `ncly csvkit max-precision` to report max precision for one column
- Use `ncly csvkit freq` to report frequent values for one column
- Use `ncly csvkit schema` to generate SQL table definitions
- Use `ncly csvkit query` to select rows from the in-memory data table
- Use `ncly csvkit create` to build an empty SQLite database from CSV schema
- Use `ncly csvkit insert` to build a populated SQLite database from CSV
- Use `ncly csvkit export` to export a local SQLite query as CSV
- Use `ncly csvkit ndjson` to convert newline-delimited JSON records
- Use `ncly csvkit from-geojson` to convert GeoJSON features
- Use `ncly csvkit fixed` to parse fixed-width records with a schema
- Use `ncly csvkit from-key` to convert the array at a JSON key
- Use `ncly csvkit parallel` to combine files by row position
- Use `ncly csvkit dialect` to generate SQL for a chosen dialect
- Use `ncly csvkit groups` to stack files with two comma-separated group labels
- Use `ncly csvkit delimit` to convert CSV to a chosen delimiter
- Use `ncly csvkit number` to add row numbers
- Use `ncly csvkit any` to match a literal in any selected column
- Use `ncly csvkit headerless` to remove the header
- Use `ncly csvkit bom` to add a UTF-8 byte order mark
