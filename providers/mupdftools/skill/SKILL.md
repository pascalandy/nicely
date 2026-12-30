---
name: mupdftools
description: Render a page of a PDF, EPUB, XPS, CBZ, or SVG file as an image or SVG, extract or search its text, read scanned pages, and convert a document to PDF, CBZ, or a printer file. Also repair, merge, trim, recolor, tile, bake, create, encrypt, decrypt, sign, and inspect PDFs, with MuPDF.
---

# mupdftools

The commands run `mutool` 1.28.7 or newer from MuPDF. It is a local program without an account or a bill.
Install it with `brew install mupdf-tools` on macOS, or `sudo pacman -S mupdf-tools` on Arch.

No command changes its input. A command that writes makes one file, and asks before it replaces one.
Run it with `--dry-run` first. The dry run makes and checks the whole result, but saves nothing. Only `run-script` does not run then.
Run `ncly describe mupdftools <command> --json` for exact flags, numeric bounds, error codes, and result schemas.

## See and convert

- `render-page` makes an image of one page, and `draw-svg` makes an SVG drawing of it
- `convert` makes a PDF of an EPUB, XPS, CBZ, SVG, or image. It also makes a CBZ or a printer file
- `extract-text` saves the text. XML and JSON add the position of each line
- `read-scan` recognizes the text of page images. It needs the Tesseract data of the language
- `search` finds a text and gives its pages. No match is a success with `found` false

## Change a PDF

- `clean` keeps some pages, or makes the file smaller. It also repairs a cut PDF, and `repaired` then warns that pages or text can be lost
- `merge` joins PDFs, `split-poster` cuts pages into tiles, and `recolor` changes the colors
- `trim` removes content outside a box for good, but keeps an element that lies partly inside
- `bake` fixes annotations and form fields in the page, so nobody can edit them
- `create` draws a new PDF from files with PDF drawing commands
- `encrypt` and `decrypt` read passwords from files only. Never put a password in a command

## Signatures

- `check-signatures` tells whether each signature is intact and trusted. Read `all_intact` and `all_trusted`, because the command succeeds with a broken signature too
- `sign` fills each empty signature field, and `clear-signatures` empties them

## Look inside a PDF

- `list-pages`, `list-resources`, and `list-layers` give sizes, fonts, images, and layers
- `extract-resource` saves an image or an embedded font by the number from `list-resources`
- `show-part` shows the outline, form fields, or JavaScript. `show-object` and `extract-stream` reach any object
- `audit-size` reports what takes space, and `trace-pages` lists the drawing calls
- `fingerprint-pages` finds color pages, and compares two renders by checksum

`run-script` runs MuPDF JavaScript. Such a script can read and write any file of the user, so run only a script that the user trusts.
`MUPDFTOOLS_DAMAGED` means a cut PDF: ask for a complete copy, because MuPDF can give wrong text after a silent repair.
Commands that change a PDF copy its pages without reading each image, so broken image data stays in the result. A few changed bytes in an image can also pass when it still decodes.
`MUPDFTOOLS_PASSWORD_REQUIRED` means a locked PDF: use `decrypt` first.
