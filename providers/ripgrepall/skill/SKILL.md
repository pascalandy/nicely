---
name: ripgrepall
description: Search local documents, archives and media for text, count lines or occurrences, find files with or without matches, and inspect extraction adapters.
---

# Search local content

Access is open. No account, key or payment is needed. Use trusted local files.
Searches use ripgrepall's default adapters with a fresh cache and require ripgrep, Pandoc, Poppler and FFmpeg.
Hidden and ignored files can be skipped. A zero count is a successful empty result.

- Choose `search` for matching lines with paths and extracted line numbers, or `exists` for a quick yes (1) or no (0)
- Choose `count` for matching lines per file, `occurrences` for individual matches, or `stats` for matching lines, matches, files searched and bytes scanned
- Use `matching` or `unmatched` to separate paths by content. Use `files` to preview candidate paths without extracting text
- Use `adapters` for known extractors including optional ones, `types` for ripgrep's filename globs, and `schema` for the configuration schema and property count

Narrow the search if captured output exceeds 16 MB or includes non-UTF-8 data.
