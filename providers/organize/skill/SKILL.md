---
name: organize
description: List, show and validate file organization rules, preview changes, or apply rules by tag.
---

# Organize files

Use `list` to find known configurations and `show` to inspect normalized rules.
Use `check` for validity and `sim` for a file-by-file preview.
Use `run` after reviewing the preview. A real run needs confirmation or `--force`.
The dry run checks inputs. Only execution can detect conflicts or partial work.
Inspect the folder before retrying. Organize can add a number to avoid a name collision.

Use simple rules with relative locations, optional tags, extension filters and
literal rename, move or copy destinations. Put copy last in a rule. Copies are published with private permissions after the run. Use sim without a tag filter to preview all rules. For example

```yaml
rules:
  - locations: [.]
    tags: [reports]
    filters: [{extension: txt}]
    actions: [{rename: report.txt}]
```

Code, deletion, templates, custom conflict policies and other rule forms are refused.
For check and show, count is the number of rules. For list it counts configs.
For sim and run it counts successful matches, which can include skipped conflicts.
Read lines for details.
