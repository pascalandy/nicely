---
name: docling
description: Convert local office documents, web pages, e-books and CSV tables to Markdown or structured documents, list model presets and inspect engine options.
---

# Docling

Docling 2.159.2 runs locally without an account or payment. Allow time for PyTorch to load on each call.

- Use `ncly docling convert` for one DOCX, PPTX, XLSX, HTML, EPUB or CSV file. Choose Markdown (md), json, yaml, html, text, doctags or latex. Start with a dry run and choose an unused destination. The dry run checks paths and the program. Conversion and publication remain pending
- Use `ncly docling models` to inspect preset metadata without downloading weights
- Use `ncly docling options` to discover engines for ocr, layout or table-structure. Supply an engine name to see its option table

Conversion uses placeholders by default. For simple HTML with sibling PNG files, choose `--html-image-fetch local --to json`. Only plain text markup and img tags with a single src attribute are supported. Use `--to chunks --chunks-type hierarchical` for HTML to JSON Lines. Convert text PDFs to Markdown with the native pipeline, without OCR. It never requests remote images or loads external plugins. Use trusted local documents.

- Try `ncly docling convert page.html page.json --to json --html-image-fetch local --dry-run` first. Use at least one image, with a simple ASCII name ending in lowercase `.png`. Avoid links, subdirectories, other attributes and rich markup
- Keep HTML under 4 MiB or equal, reconstructed markup within 32 MiB and each PNG within 8 MiB and 16 million pixels. The same image limits apply to the embedded result
- Use `ncly docling convert page.html page.jsonl --to chunks --chunks-type hierarchical`. Hybrid tokenization and remote services are unavailable
- Use `ncly docling convert report.pdf report.md` for text PDFs starting with `%PDF-`. The dry run checks the signature. Text extraction remains pending
