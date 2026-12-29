---
name: pdfcpu
description: Merge, split, reorder, rotate, resize, crop, stamp, watermark, and protect local PDF files with pdfcpu. Also fill forms from JSON or CSV, print booklets and posters, turn images into a PDF, and read or change bookmarks, attachments, keywords, and signatures.
---

# pdfcpu

Use `ncly pdfcpu` when a user wants a changed PDF, or facts about one. It needs the program `pdfcpu` 0.16.4 or newer (`ncly doctor pdfcpu`), and no account, key, or network.

## Choose a command

- Look first: `ncly pdfcpu info`, and `ncly pdfcpu validate` for a damaged file
- Join or cut documents: `ncly pdfcpu merge`, `ncly pdfcpu split`, `ncly pdfcpu trim`, `ncly pdfcpu collect`, `ncly pdfcpu pages insert`, and `ncly pdfcpu pages remove`
- Change the shape: `ncly pdfcpu rotate`, `ncly pdfcpu resize`, `ncly pdfcpu zoom`, `ncly pdfcpu crop`, and `ncly pdfcpu boxes add` for a print shop
- Print: `ncly pdfcpu nup` saves paper, `ncly pdfcpu booklet` folds, and `ncly pdfcpu grid` gives an overview. `ncly pdfcpu poster`, `ncly pdfcpu ndown`, and `ncly pdfcpu cut` spread a large page over small paper
- Make a PDF: `ncly pdfcpu import` for images, and `ncly pdfcpu create` for a JSON description
- Supply a nonempty image to `ncly pdfcpu import`. An empty file has no picture to import
- Mark pages: `ncly pdfcpu stamp add` draws over the content, and `ncly pdfcpu watermark add` behind it
- Take parts out: `ncly pdfcpu extract`, `ncly pdfcpu images list`, and `ncly pdfcpu attachments extract`
- Fill forms: run `ncly pdfcpu form export`, edit the values, then run `ncly pdfcpu form fill`. For many people, use `ncly pdfcpu form multifill` with a CSV file whose header holds the field names
- Protect: `ncly pdfcpu encrypt`, `ncly pdfcpu decrypt`, `ncly pdfcpu changeupw`, `ncly pdfcpu changeopw`, and `ncly pdfcpu permissions set`
- Check a signed document: `ncly pdfcpu signatures validate`

## Know before a call

- Each change writes a new file. Pass `--force` to replace an existing one. The source and the output must differ
- A command that fills a folder replaces no file. Choose a new folder when it refuses
- `--dry-run` does the whole work in private, so its numbers are the real ones
- Only the commands about protection and `info` take a password file. For another command, run `decrypt` first
- Write each password alone in a private file. Never put one in an argument
- `encrypt` without `--user-password-file` gives a PDF that anybody can open. The permissions then rely on the good will of the reader
- pdfcpu does not tell a stamp from a watermark in an existing file. The update and remove commands act on both kinds
- `validate` reads the structure, and not the content of each page. A page with damaged text can still pass every command. Run `ncly qpdf check` when a file looks wrong
- A change breaks each signature. `breaks_signatures: true` says that the source had one
- `signatures validate` works offline. It proves that the content did not change. It does not prove that the certificate is trusted or still valid
- `split --bookmarks` leaves out the pages before the first bookmark. Compare `pages` with `source_pages`
- Only the 14 standard PDF fonts exist, such as Helvetica, Times, and Courier. A form field with another font refuses a change with `PDFCPU_UNSUPPORTED_PDF`
- The JSON for `create` follows https://pdfcpu.io, and each image must be a local file
- `viewerpref set` reads JSON such as `{"HideToolbar": true, "NumCopies": 2}`

For OCR, use `ncly tesseract`. To read text, use `ncly poppler`. To make a file smaller with lower image quality, use `ncly ghostscript`.

Run `ncly describe pdfcpu merge --json` (or another subcommand) for flags and result schemas.
