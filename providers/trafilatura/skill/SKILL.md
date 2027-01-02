---
name: trafilatura
description: Extract article text, links, image references, and metadata from saved local HTML in text, Markdown, JSON, XML, TEI, CSV, or HTML, with optional language filtering.
---

# trafilatura

Requires Trafilatura 2.4.0 or newer (`ncly doctor trafilatura`) and needs no account, key, payment, or network access.
Language filtering also requires `py3langid` in the same Python environment as Trafilatura; the version probe alone cannot confirm it.

- Use `ncly trafilatura extract` to extract the main article from one local HTML file or standard input (`-`) without fetching external links or images
- Choose JSON with metadata when you need structured fields such as title, author, and publication date alongside the body text
- Favor precision to reduce boilerplate noise, or recall to keep more text; the two modes are mutually exclusive
- Only enabled switches count toward this limit. If you repeat a switch, its last value wins
- Unreadable or non-regular inputs fail with `TRAFILATURA_INPUT`; pages with no main article text fail with `TRAFILATURA_EMPTY` rather than returning comments alone
- Declared provider error codes live in `manifest.toml`
- Run `ncly describe trafilatura extract --json` for flags, valid formats, and the result schema
