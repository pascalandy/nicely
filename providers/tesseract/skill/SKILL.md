---
name: tesseract
description: Read text from a local image, or write it as hOCR, TSV, ALTO XML, or a searchable PDF, and list installed OCR languages, with Tesseract.
---

# tesseract

Tesseract 5.5.5 is required. It runs locally with no account, key, or network. Install it with `brew install tesseract` on macOS or `sudo pacman -S tesseract` on Arch Linux.
Every OCR command keeps the input unchanged and refuses to overwrite an existing output without `--force` or interactive confirmation.
Inputs named `*.txt` are refused, because Tesseract reads a `.txt` file as a list of image paths.
A blank image gives `TESSERACT_EMPTY_OUTPUT`, because the output would be empty.

- Use `ncly tesseract text` to read the text of one local image into a `.txt` file; test with `--dry-run` first. Only this command takes `--ocr-lang` and `--psm`
- Use `ncly tesseract hocr` for hOCR HTML with word positions
- Use `ncly tesseract tsv` for one row per word with its box and confidence
- Use `ncly tesseract alto` for ALTO XML layout
- Use `ncly tesseract pdf` for a searchable PDF that keeps the image
- Use `ncly tesseract languages` to list the installed languages before passing `--ocr-lang`
- Use `ncly tesseract parameters` or `ncly tesseract fonts` only to inspect the engine
