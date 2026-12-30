---
name: calibre
description: Convert between EPUB and PDF or list built-in Calibre recipes.
---

# calibre

Use Calibre 9.19.0 or newer locally without an account, key or payment.
Use trusted books only. Conversion may change pagination, fonts and layout.
Books must fit within 128 MiB and EPUB contents within 512 MiB expanded.
Scanned PDFs may need OCR first. Check the text in the resulting book.

Run `ncly calibre epub-to-pdf book.epub book.pdf --dry-run` or
`ncly calibre pdf-to-epub book.pdf book.epub --dry-run` first.
The preview converts a private copy and checks the result without publishing it.
Remove `--dry-run` to save it. Add `--force` only to replace an existing file.

An occupied destination needs confirmation even in a preview. Use the same
flags for both calls. If the destination changes during rendering, inspect
it and choose a new path. Encrypted PDFs and unsupported page trees are
refused. EPUB books need a local manifest and XHTML reading order.

Use `ncly calibre list-recipes --json` to find the names and count of
built-in recipes. This reads the local catalogue. Web recipes that fetch articles from
remote feeds need downloads. This command only lists recipes.

A successful conversion returns `verified: true` after checking the structure
of the rendered book. This does not measure fidelity to the original.
