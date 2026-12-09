---
name: qpdf
description: Use to inspect, validate, merge, split, rotate, encrypt, decrypt, or optimize PDFs, edit PDF metadata, and manage embedded files.
---

# qpdf

qpdf works locally without an account, key, network, or payment.
Read `ncly skill view nicely` before using these commands.
`ncly describe qpdf --json` gives their inputs and result types.

- Use `qpdf pdf count` to count pages
- Use `qpdf pdf inspect` for PDF objects, pages, forms, encryption, and attachments in JSON
- Use `qpdf pdf encrypted` and `qpdf pdf password` to test encryption and password requirements
- Use `qpdf pdf check`, `linearization`, `hints`, `pages`, `xref`, `object`, and `encryption` for diagnostic text
- Use `qpdf attachment list` for attachment diagnostics and `qpdf attachment extract` to export one embedded file
- Use `qpdf pdf write` to rewrite, combine, split, rotate, encrypt, decrypt, or optimize a PDF
- The write command also changes metadata, page labels, annotations, layers, and embedded files
- The write command imports, updates, and exports qpdf JSON

Dry-run each writing call first. File outputs need an existing parent.
An existing output needs explicit confirmation. A directory output must be new.
All output files are staged and checked before publication.
PDF and stream exports use private file permissions.
Ordinary file writes keep no run record.

Page sources, layers, and attachments use JSON arrays in regular files.
Page sources have `file`, `range`, and `password_file` fields.
Layers have `file`, `from`, `to`, `repeat`, and `password_file` fields.
Attachments have `file`, `key`, `filename`, `description`, `mimetype`, `creationdate`, and `moddate` fields.
Attachment copy sources have `file`, `password_file`, and `prefix` fields.
Dates use the PDF date format. Each array holds at most 1,000 entries.
Unknown fields are rejected.

File passwords enter through regular files. They are never command-line password values.
Diagnostic encryption output can contain document passwords or encryption keys.
Treat that output as private. qpdf warnings fail unless the caller explicitly suppresses their exit.
Output validation errors always prevent publication and return QPDF_INVALID_OUTPUT.
Failed diagnostic commands include the tool report in the error message.
Write results include tool diagnostics when qpdf emits them.
Each qpdf invocation has a 60-second limit and a 128 MB captured-output limit.
This bounds inspection, diagnostic streams, and attachment extraction.
Static encryption vectors and weak cryptography are for compatibility tests only.

Inspection can check qpdf's diagnostic JSON schema. That schema does not cover
exported JSON. Asking for the diagnostic schema test on an export fails
without publishing the file, even when the tool reports exit zero.
