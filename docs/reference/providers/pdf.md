# PDF providers

Which PDF providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `ghostscript` | external | `gs` | none | none | Render pages, rewrite PDF or PostScript files, extract text, and validate documents with Ghostscript | Distilled; verified with `just distill verify` |
| `img2pdf` | external | `img2pdf` | none | none | Put images on the pages of a PDF or PDF/A-1b document without quality loss | Distilled; verified with `just distill verify` |
| `mupdftools` | external | `mutool` | none | none | Render, convert, search, repair, protect, sign, and inspect PDFs and other documents with MuPDF | Distilled; verified with `just distill verify` |
| `ocrmypdf` | external | `ocrmypdf`, `tesseract`, `gs`, `unpaper`, `pngquant` | none | none | Recognize text, remove OCR layers, produce PDF/A, optimize and label PDFs | Distilled; verified with `just distill verify` |
| `pdfcpu` | external | `pdfcpu` | none | none | Inspect, edit, assemble, stamp, fill, and protect local PDF files with pdfcpu | Distilled; verified with `just distill verify` |
| `pdfgrep` | external | `pdfgrep` | none | none | Find the pages of PDF files that hold a text or a pattern, and count or list the matches | Distilled; verified with `just distill verify` |
| `pdftk` | external | `pdftk` | none | none | Join, split, turn, stamp, protect, and fill PDF files with pdftk | Distilled; verified with `just distill verify` |
| `poppler` | external | `pdftotext` | none | none | Extract the text of PDF files, with its layout or the position of each word | Distilled; verified with `just distill verify` |
| `qpdf` | external | `qpdf` | none | none | Inspect and transform PDF files | Distilled; live proof in [W27B](../../../plan/waves/W27B-provider-distillation.md) |
| `weasyprint` | external | `weasyprint` | none | none | Print a local HTML page to a PDF file, with attachments, form fields, tags, or a PDF/A, PDF/UA, or PDF/X variant | Distilled; verified with `just distill verify` |
