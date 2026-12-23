---
name: ghostscript
description: Render a page of a PDF or PostScript file to PNG or JPEG, rewrite a PDF or PostScript file as a PDF with a size or quality preset, extract its text, or check that it opens cleanly, with Ghostscript.
---

# ghostscript

Ghostscript 10.08.0 or newer (`gs`) is required. Install it with `brew install ghostscript` on macOS or `sudo pacman -S ghostscript` on Arch.
The account is not needed: it is a local program with no access and no billing.

Every command reads one local PDF or PostScript file, checks that its content is one of those formats, and never changes the input.
Every command that writes refuses to replace an existing output without `--force` or an interactive confirmation.
Images and PDFs publish only after passing full format and structure checks. `extract-text` checks non-empty UTF-8 with CRLF line endings; truncation at a line boundary cannot be detected independently of Ghostscript.
Run a writing command with `--dry-run` first.

- Use `ncly ghostscript render-page` to turn one page into a PNG (default) or JPEG image, with `--page` and `--resolution`
- Use `ncly ghostscript rewrite-pdf` to write a PDF from a PDF or PostScript file, with `--settings` set to `default`, `screen`, `ebook`, `printer`, or `prepress`
- Use `ncly ghostscript extract-text` to write the text of a document to a UTF-8 file with CRLF line endings
- Use `ncly ghostscript validate-document` to check that a document opens and renders without a Ghostscript error, without writing a file

A document with a damaged cross-reference is refused with `GHOSTSCRIPT_INPUT_INVALID`. Ghostscript repairs some other damage silently, so `validate-document` cannot prove that a file is undamaged.
A page past the last page is refused with `GHOSTSCRIPT_PAGE_OUT_OF_RANGE`.
An output name that contains `%` is refused, because Ghostscript reads `%` as a page-number pattern.
