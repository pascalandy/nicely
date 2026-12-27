---
name: qpdf
description: Inspect, check, merge, split, rotate, overlay, encrypt, decrypt, or linearize PDFs. Manage attachments, forms, and metadata, optimize images, or convert PDFs to and from JSON.
---

# qpdf

qpdf runs locally and needs no account, key, or payment.

Use `ncly qpdf check` to detect structural and stream errors before you rely on a PDF.

Use `ncly qpdf inspect` to answer questions about encryption, passwords, or linearization.
Use it to count pages, examine page objects and images, or read the cross-reference table.

Use `ncly qpdf json export` to inspect a PDF as JSON and `ncly qpdf json write` to save JSON to a file.
Use `ncly qpdf json create` to build a PDF from qpdf JSON and `ncly qpdf json update` to apply JSON changes to an existing PDF.

Use `ncly qpdf page select` to extract, reorder, or merge pages.
Use `ncly qpdf page split` to put pages or groups of pages in separate files.
Split pages and external JSON streams need temporary space for the complete set. Concurrent changes stop publication.
Use `ncly qpdf page rotate` to correct page orientation.
Use the overlay and underlay commands under `ncly qpdf page` for stamps or backgrounds.
Use the page label commands when a document needs displayed numbers that differ from physical page positions.

Use `ncly qpdf encrypt` to protect a PDF or set access permissions.
Use `ncly qpdf decrypt` to produce an unencrypted copy.
Use `ncly qpdf remove-restrictions` to drop restrictions and `ncly qpdf copy-encryption` to reuse settings from another PDF.
Use `ncly qpdf linearize` for PDFs that need to display pages before the full file has downloaded.

Use `ncly qpdf attachment` to list, extract, add, copy, or remove embedded files.
Use `ncly qpdf form` to flatten annotations, generate field appearances, or remove interactive forms.
Use `ncly qpdf metadata remove` to strip document information, XMP, or structure data.

Use `ncly qpdf rewrite` to change PDF compression, stream handling, object storage, or version.
With `--replace-input`, allow space for a private copy. A concurrent edit stops replacement of the PDF and its backup.
Use `ncly qpdf optimize-images` to reduce image size when JPEG compression fits the document.
