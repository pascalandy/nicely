---
name: markitdown
description: Turn a local Word, PowerPoint, Excel, PDF, HTML, EPUB, Outlook .msg, CSV, JSON, XML, or ZIP file into Markdown that an agent can read, with markitdown.
---

# markitdown

markitdown 0.1.10 or newer is required, with its extra `[all]`. It is free, needs no account, and stays on this machine.

## Choose a command

- Use `ncly markitdown convert` for one local file. Its extension gives the format. `--dry-run` does the whole conversion, and saves nothing
- Use `ncly markitdown pipe - <output>` for the output of another program. Add `--extension` when you know the type
- Use `ncly markitdown pipe <file> <output> --charset latin1` when accents come out wrong. markitdown guesses the charset of a text file, and a short text can fool it
- Add `--keep-data-uris` only when you need the embedded images. They make the Markdown much larger
- For the text of a PDF with its layout or its word positions, use `ncly poppler` instead

## Know the limits

- A scanned PDF has no text, so the command exits 2 with `MARKITDOWN_EMPTY_OUTPUT`. Run OCR first, such as with ocrmypdf. In a PDF with some scanned pages, those pages are missing without a warning
- JSON and XML come out as they are. An RSS or Atom feed becomes headings and text
- A web address is refused. Download the page first
- An image, a sound, or a video is refused, also inside a ZIP. Use `ncly tesseract` for the text of an image
- `MARKITDOWN_ROUNDED_NUMBERS` says that a workbook has numbers that lost digits. One empty cell in a column is enough: 4540123456781234 becomes 4.540123e+15. Never copy such an amount or account number
- A formula without a saved result comes out as NaN. Hidden sheets and slides come out like the others
- Comments of a workbook, and headers and footers of a Word document, are left out
- A CSV file needs commas. One with semicolons comes out as one column
- A `|` in a cell of a workbook or a Word table is not escaped, so that row shows one column too many
- A ZIP gives one section per file. Read `skipped` in the answer: it names the files that markitdown could not convert
- An existing output needs `--force`
