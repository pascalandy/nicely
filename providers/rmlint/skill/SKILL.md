---
name: rmlint
description: Find empty or duplicate files and folders, compare or hash files, and save local reports.
---

# rmlint

Local scans need rmlint 2.11.0 or newer. Access is open and free. No account or key is needed.

Use `duplicates` for a JSON list of groups, including the original of each group. Choose `csv` for a spreadsheet, or `compare` for a slower byte comparison. Choose `protect` when the second file or folder should supply the original for matching groups. Use `empty` to find zero-byte files separately.

Use `replay` with a previous rmlint JSON report and a search root to filter saved results. Missing or changed files may disappear. Run a fresh scan to discover new copies.

Hidden files and symbolic links are not scanned. When `unreadable` is not 0, the report lacks files that rmlint could not read. Fix their permissions and scan again before you trust it. Hard links to one file count as copies, but removing one frees no space.

Use `duplicate-directories` for folders with matching contents and `empty-directories` for empty folders. Both write JSON. Directory findings count folders, including originals. The JSON can also list the files that belong to a matching folder.

Use `equal FILE OTHER` to get a boolean for two readable regular files. A difference returns `equal: false` successfully. Use `hash FILE` to read its BLAKE2b-512 digest and its length in bits (`digest_bits`).

Only `script SOURCE REPORT.txt` generates shell text with removal commands. Inspect it strictly as text. Never execute or source it. Choose a non-executable destination outside the scan, as the report can contain untrusted filenames.

File findings count all rows, including originals. Keep reports outside the scanned folders. Preview publication with `--dry-run`. Only replace an existing report with permission.
