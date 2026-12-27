---
name: ocrmypdf
description: Make a scan searchable, save recognized text, strip invisible OCR, straighten pages, optimize a PDF, set metadata or convert to PDF/A.
---

# OCRmyPDF

Use `ncly ocrmypdf process` for one local PDF or image. It runs offline without an account, key or payment. Install OCRmyPDF, Tesseract with the requested language data, Ghostscript, unpaper and pngquant.
An empty file fails preparation before the converter starts.

- Choose OCR for scans. Select pages or straighten them first. A sidecar holds newly recognized text only
- Skip existing text to keep it, redo an old OCR layer, or force recognition to rasterize the page. Strip removes invisible text without recognizing it
- Disable OCR to archive a scan as PDF/A or optimize it. Compression can increase file size. High optimization and final cleaning may lose detail
- Use metadata fields to label the result. Keep the original, especially for signed documents
- A dry run performs the conversion privately. Publication writes the PDF first. If writing the sidecar fails, inspect the PDF before retrying
