---
name: yq
description: Query, edit in place, convert, merge, split, and check local YAML, TOML, XML, CSV, TSV, INI, HCL, Lua, properties, and JSON files, and read or change the front matter of Markdown files.
---

# yq

`yq` 4.54.1 or newer of `mikefarah/yq` is required. Another program has the same name. It needs no account and no network.
A command that writes refuses an existing file without `--force` or a confirmation. Only `edit` changes its input.

- Use `ncly yq query` to read values from data files into the answer. The answer is JSON, so use `ncly yq transform` for a large result
- Use `ncly yq transform` to convert a file, such as YAML to JSON or XML to YAML, or to write a changed copy
- Use `ncly yq edit` to change a configuration file in place and keep its comments. yq can move blank lines and spaces
- `edit` refuses a file when yq would lose a comment or a value. This is usual for INI and Lua, and for some comments of HCL and TOML
- A write from HCL to HCL works only for a file of plain values, such as `.tfvars`. A file with a reference, a call, or a template in a text of several lines is refused. Reading such a file works. A new map becomes a block such as `m { }`. A write that would turn a map such as `m = { }` into a block is refused
- A key that stands twice in one YAML, JSON or TOML map, or in a CSV header, is refused. In INI and properties, only the last value counts, and `edit` drops the others
- In CSV and TSV, a code such as `01234` or `1e5` stays a text. Compare it with a text: `.zip == "01234"`
- Use `ncly yq combine` to merge several files, such as a base configuration and its overrides
- Use `ncly yq split` to write each document or list item to its own file
- Use `ncly yq build` to create a configuration file from an expression alone
- Use `ncly yq text` to write plain texts, one per line, for a tool that reads no structured data
- Use `ncly yq check` to test a condition. A false condition is a success with `passed` false, so read `passed`
- Use `ncly yq inspect` to find the line, the type, or the comments of a value
- Use `ncly yq front-matter query` and `ncly yq front-matter transform` for the YAML block at the top of a Markdown file

For JSON files alone, `ncly jq` gives a richer filter language.

Run a write with `--dry-run` first. The dry run makes and checks the whole output, then drops it.
Read `complete` in the answer of a write. It is false when the format lost a value:

- INI drops a map inside a section
- CSV drops a key that the first row lacks
- TOML drops a null

An expression cannot read the environment or another file, and cannot start a program. Write each value in the expression itself, as JSON text.
A YAML file that was cut at the end of a line is still valid YAML, so no command can detect it.
Each input is at most 100 MB, and a run stops after 10 minutes.
