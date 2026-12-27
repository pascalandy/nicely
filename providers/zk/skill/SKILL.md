---
name: zk
description: Create and preview Markdown notes in a local zk notebook, search by text, inspect links, tags and configuration, and refresh the index.
---

# zk

Use zk 0.15.7 or later. It runs locally for free without an account.
Pass the notebook directory on every call. Use trusted notebook configurations and templates.

- Start with `ncly zk init notes --dry-run` for a directory that does not exist
- Render a title with `ncly zk preview notes --title "First note"`. A random filename can change on creation
- Save with `ncly zk new notes --title "First note"`. Use a root-level filename and a template that produces nonempty text. Existing files are protected
- Search with `ncly zk list notes --match First` or inspect links with `ncly zk graph notes`. Both accept an optional search query. zk treats commas as separators even inside quotes and requires every query to match
- Count tags with `ncly zk tags notes`. Inspect settings with `ncly zk config notes aliases`, substituting filters or extras as needed
- Refresh the database with `ncly zk index notes`. Searches, tag counts and configuration reads also open or update the database

Use `--dry-run` before writes. It checks prerequisites and paths without opening the database. Use preview to see the rendered text.
