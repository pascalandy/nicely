---
name: tmsu
description: Tag local files, search by tag or value, find duplicates and repair stale tag records.
---

# TMSU

Use TMSU 0.7.5 locally without an account or payment. Run `init` on an existing folder, then work from that folder. Each command uses its .tmsu/db even if TMSU_DB points elsewhere.

- Use `tag` and `untag` for one file and one tag or assignment such as year=2015 at a time
- Use `files` for a query, `tags` for one file, `values` for one tag and `untagged` to scan a folder
- Use `dupes` for groups of tagged files with equal content. Each result contains the paths of one group on separate lines
- Use `copy` to keep both tags, `rename` to change a name, `merge` to combine associations and `delete` to remove a tag everywhere
- Use `imply` to make queries for the second tag include files with the first
- Use `info` for database size and `status` for tagged (T), changed (M) or missing (!) files. Use `repair` to update fingerprints and look for moved files under the current folder. If files remain missing, inspect `status` before making more changes

Preview changes with `--dry-run`. Confirm destructive edits with `--force`. Only execution checks tag relationships and query syntax.
