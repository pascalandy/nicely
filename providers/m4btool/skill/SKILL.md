---
name: m4btool
description: Merge tracks, split audiobooks, align chapter marks to silence and edit local metadata.
---

# Audiobooks

Use `ncly m4btool meta book.m4b` to inspect tags and chapter count.
For writes give a new destination first and run with `--dry-run` before writing.
Keep the original. Metadata edits and silence adjustment produce copies.
Use split for one file per chapter or split-fixed for timed MP3 parts.
Enable curl, zip, iconv and intl in PHP. Supply local files only.

Use whole seconds from 1 to 86400 for split-fixed. Use JPEG or PNG cover art.
For import-chapters, give increasing HH:MM:SS.mmm Title lines within the book.
Use lowercase keys such as artist, name or album for remove.
Split publication requires exclusive directory rename on Linux or macOS.
