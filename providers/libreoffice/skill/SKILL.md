---
name: libreoffice
description: Convert local office documents, spreadsheets and slides with LibreOffice, or read text and embedded script source.
---

# LibreOffice

Use trusted local files. Office ZIP packages must match their extension and have no trailing bytes. Each call starts headless with a fresh private profile. No account is required.

- Preview with `ncly libreoffice convert report.odt report.pdf --dry-run`. Choose a free destination and repeat without the flag. The preview checks paths and programs. LibreOffice checks filter compatibility during conversion
- Choose PDF for fixed pages, DOCX, ODT, RTF, HTML, TXT or EPUB for documents. Choose XLSX, ODS or CSV for tables. Choose PPTX or ODP for slides and PNG, JPG or SVG for a page image. Only one output file is supported
- EPUB export requires a working Writer export filter.
- Use `ncly libreoffice text report.odt` to read document text
- Use `ncly libreoffice scripts report.odt` to inspect script libraries without executing macros
