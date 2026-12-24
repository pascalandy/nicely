---
name: jq
description: Query, filter, reformat, sort, build, and check local JSON files, or run jq filters on text lines and JSON text sequences.
---

# jq

`jq` 1.8.2 or newer is required. It needs no account and no network.
Every command keeps its input files unchanged. A command that writes refuses an existing output without `--force` or a confirmation.

- Use `ncly jq query` to read values from JSON files into the answer. Its answer holds at most 1 MB, so use `ncly jq transform` for a larger result
- Use `ncly jq transform` to write a changed, sorted, or reformatted JSON file
- Use `ncly jq text` to write plain strings, such as CSV lines, for a tool that reads no JSON
- Use `ncly jq build` to create a JSON file from variables alone
- Use `ncly jq lines` to turn the lines of a text file or log into JSON values
- Use `ncly jq stream` when a JSON file is too large to load whole, or to inspect a damaged one
- Use `ncly jq seq` for a JSON text sequence (RFC 7464)
- Use `ncly jq check` to test a condition. A false condition is a success with `passed` false, so read `passed`
- Use `ncly jq test` to run a jq test file. Failed tests also give `passed` false

Run a write with `--dry-run` first. The dry run executes the filter without a file, so it finds the same errors.
A filter can read the environment through `env`. Run only filters that you trust, and never pass a secret as a variable.
A run stops after 10 minutes. A file `~/.jq` is ignored, so a filter gives the same result on every machine.
