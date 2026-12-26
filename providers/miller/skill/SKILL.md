---
name: miller
description: Convert, filter, sort, join, reshape, deduplicate, summarize, and split local CSV, TSV, JSON, YAML, and other record files, and compute statistics on their fields.
---

# miller

Miller (`mlr`) 6.25.0 or newer is required. It needs no account and no network.
Each command runs one verb of Miller on local files, and keeps the input files unchanged.
Without `--output`, the records come back in the answer, up to 1 MB. With `--output`, they go to a new file.
The extension of a file gives its format. Name another format with `--from` and `--to`.

- Start with `ncly miller describe` or `ncly miller summary` on an unknown file. Use `ncly miller check` to test that it parses
- Use `ncly miller cat` to convert between formats, to join files with the same fields, or to read an unusual CSV file. It alone has every format option, so convert such a file first
- Use `ncly miller filter` to keep records by a condition, and `ncly miller put` to compute fields. An expression returns results only as fields or with `emit`
- Use `ncly miller cut`, `reorder`, `rename`, `label`, `template`, and `regularize` to choose, order, and name fields
- Use `ncly miller sort`, `head`, `tail`, `top`, `uniq`, and `grep` to order and pick records
- Use `ncly miller count`, `count-distinct`, `most-frequent`, `stats1`, `stats2`, and `merge-fields` for counts and statistics
- Use `ncly miller step`, `rank`, `fraction`, and `histogram` for running totals, ranks, shares, and distributions
- Use `ncly miller join` to combine two files on a field, and `ncly miller reshape` to turn columns into rows or back
- Use `ncly miller nest`, `flatten`, `unflatten`, and `json-parse` for fields that hold several values
- Use `ncly miller fill-down`, `fill-empty`, `clean-whitespace`, `sub`, `gsub`, and `ssub` to repair values
- Use `ncly miller unsparsify` before a CSV output when the records have different fields
- Use `ncly miller sample`, `bootstrap`, and `shuffle` with `--seed` for a random result that repeats
- Use `ncly miller split` to write one file for each group or size
- Use `ncly miller lecat`, `hex`, `unhex`, and `termcvt` to look at bytes and repair line endings

In a JSON or YAML result, a value such as `+14185551234` or `0xff` of a CSV file stays a text. Miller still computes with it as a number.
Some formats have no quotes: `csvlite`, `tsvlite`, `dkvp`, `nidx`, `xtab`, `dcf`, `recutils`, `asv`, and `usv`. A value or a field name that such a format cannot hold is refused, because each write is read back and compared.
A CSV or TSV file has one line of names. A record with other fields than the first one is refused, so use `ncly miller unsparsify` before.
The formats `pprint`, `box`, and `markdown` are for people. They refuse a line break, but a space can make them unreadable for a program.
A JSON file where one map holds a key twice is refused.

`ncly describe miller` lists every verb. To apply several verbs, write a file and give it to the next command.
Miller ignores a field name that no record has, and exits without an error. Check the names with `ncly miller describe` when a result looks unchanged.
Run a write with `--dry-run` first. The dry run does the same work without the output file, so it finds the same errors.
An expression can read the environment through `ENV`. Never pass a secret in an expression.
