---
name: organize
description: List, show and validate file organization rules, preview changes, or apply rules by tag.
---

# Organize files

Organize runs locally on your files. No account, key, or payment is needed.

Run `ncly describe organize run --json` (or another runnable command) for flags and result schemas.

Use `ncly organize list` to find known configurations and `ncly organize show` to inspect normalized rules.
Use `ncly organize check` for validity and `ncly organize sim` for a file-by-file preview.
Use `ncly organize run` after reviewing the preview.
A real run needs confirmation or `--force`.
The dry run checks inputs.
Only execution can detect conflicts or partial work.
Inspect the folder before retrying.
Organize can add a number to avoid a name collision.

Use simple rules with relative locations, optional tags, extension filters, and literal rename, move, or copy destinations.
Put copy last in a rule.
Copies are published with private permissions after the run.
Use `ncly organize sim` without a tag filter to preview all rules.

```yaml
rules:
  - locations: [.]
    tags: [reports]
    filters: [{extension: txt}]
    actions: [{rename: report.txt}]
```

Code, deletion, templates, custom conflict policies, and other rule forms are refused.
For `check` and `show`, `count` is the number of rules.
For `list`, `count` is the number of configs.
For `sim` and `run`, `count` is successful matches, which can include skipped conflicts.
For `run`, `results` reports each item's `ok` status, `path`, and `message` or `errors`, exiting 1 on partial batches.
Read `lines` for details.
