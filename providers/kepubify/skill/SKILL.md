---
name: kepubify
description: Convert an EPUB book to a Kobo EPUB book (KEPUB) for a Kobo reader. Give it typographic quotes and dashes, extra CSS, forced or disabled hyphenation, or replaced text, and convert an existing KEPUB again with new options.
---

# kepubify

kepubify is free and local. It needs no account or key. Version 5.1.0 or newer is required.

- Use `ncly kepubify convert` when a user has an EPUB book and a Kobo reader. A KEPUB gives quicker page turns and reading statistics there
- Name the output `.kepub.epub`. A Kobo reader opens a file named only `.epub` as a plain EPUB. Use `.kepub` only for a Calibre library
- A book with DRM gives `KEPUBIFY_INPUT_ENCRYPTED`. Nicely does not remove DRM, so ask the user for a copy without it
- A damaged book gives `KEPUBIFY_INPUT_INVALID`. The command reads the whole book first, because kepubify alone copies damaged pictures without an error
- A book that is already a KEPUB gives `KEPUBIFY_INPUT_KEPUB`. Convert it again only to apply new options. When the original EPUB is at hand, convert that one instead
- With `missing_documents` above 0, the source names chapters that it does not hold. Tell the user, because the converted book lacks them too
- A replacement works on the XHTML after the conversion, and it is case-sensitive. It also changes tags, attributes, and styles
- A sentence stands in its own span, so a text that runs over two sentences is not found. With `replacements` at 0, nothing changed
- With `typographic_marks` at 0 after a request for smart punctuation, the book has no such marks
- An existing output needs `--force`, so run `--dry-run` first. It makes and checks the whole book, but saves nothing
