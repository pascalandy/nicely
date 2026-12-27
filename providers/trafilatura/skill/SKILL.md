---
name: trafilatura
description: Extract article text, links, image references and metadata from saved HTML in text, Markdown, JSON, XML, TEI, CSV or HTML.
---

# Trafilatura

Use `trafilatura extract` to read a local page without fetching its links or images.
Pass a file or pipe HTML through `-`. Choose JSON with metadata for a title, author and publication date when available.
Choose precision to reduce clutter or recall to retain more text. CSV uses tabs.
The Nicely JSON envelope carries the selected document in `content` and its UTF-8 length in `bytes`.
Every format requires main article text. Metadata or comments alone fail with `TRAFILATURA_EMPTY`.
Trafilatura 2.4.0 needs no account, key, payment or network for this command.

Use `--target-language fr` to keep French articles. Supply a lowercase two-letter ISO 639-1 code.
A mismatch gives `TRAFILATURA_EMPTY`. If Trafilatura warns that it skipped detection, the command returns `PREREQ_MISSING`.
The filter needs py3langid in the same environment as Trafilatura. The version check alone cannot confirm its presence.
