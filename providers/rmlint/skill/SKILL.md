---
name: rmlint
description: Find duplicate or empty files, compare copies byte by byte, prefer originals in a chosen folder, or regenerate a local JSON or CSV report.
---

# rmlint

Local scans need rmlint 2.11.0 or newer. Access is open and free. No account or key is needed.

Use `duplicates` for a JSON list of groups, including the original of each group. Choose `csv` for a spreadsheet, or `compare` for a slower byte comparison. Choose `protect` when the second file or folder should supply the original for matching groups. Use `empty` to find zero-byte files separately.

Use `replay` with a previous rmlint JSON report and a search root to filter saved results. Missing or changed files may disappear. Run a fresh scan to discover new copies.

Findings count all rows, including originals. Keep reports outside the scanned folders. Preview publication with `--dry-run`. Only replace an existing report with permission. None of these commands generates a cleanup script.
