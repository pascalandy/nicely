---
name: zk
description: Create and preview Markdown notes in a local zk notebook, search by text, inspect links, tags and configuration, and refresh the index.
---

# zk

Use zk 0.15.7 or later. It runs locally for free without an account.
Pass the notebook directory on every call. Use trusted notebook configurations and templates.
For preview and new, use a real .zk/templates directory. Relative links to regular template files inside the notebook work. Links to directories or outside the notebook fail.

- Start with `ncly zk init notes --dry-run` for a directory that does not exist
- Render a title with `ncly zk preview notes --title "First note"`. A random filename can change on creation. Preview can return empty text
- Save with `ncly zk new notes --title "First note"`. Use a template that produces nonempty text. Both preview and new require a filename directly in the notebook root. Existing files are protected
- Search with `ncly zk list notes --match First` or inspect links with `ncly zk graph notes`. Both accept an optional search query. zk treats commas as separators even inside quotes and requires every query to match
- Count tags with `ncly zk tags notes`. Inspect settings with `ncly zk config notes aliases`, substituting filters or extras as needed
- Refresh the database with `ncly zk index notes`. Searches, tag counts and configuration reads also open or update the database

Use `--dry-run` before writes. It checks prerequisites, paths and TOML syntax without opening the database. Use preview to see the rendered text.
