---
name: qpdf
description: Use to merge, split, rotate, or select PDF pages, overlay a stamp, encrypt or decrypt a PDF, check its password, check or repair a PDF, linearize it for the web, compress it or its images, add, list, extract, or remove attachments, set page labels, flatten annotations or forms, remove metadata, or export a PDF as JSON, with ncly qpdf.
---

# qpdf

The `qpdf` provider runs qpdf, a free program under the Apache License 2.0. It needs no account and no key, only qpdf on the machine. `ncly describe qpdf <command> --json` gives the flags of each command.

## Read a PDF

- `qpdf check` checks the structure of a PDF. A file with problems still answers, with `valid` false and its `problems`. Use it first on a file from someone else
- `qpdf pages count` counts the pages. `qpdf pages list` lists them with their objects, and their images with `--images`
- `qpdf encryption status` tells whether a PDF is encrypted, without a password. `qpdf password check` tells whether a password opens it
- `qpdf encryption show` shows the permissions of an encrypted PDF
- `qpdf attachment list` lists the attachments. `qpdf attachment extract` writes one to a file
- `qpdf linearization check` tells whether a PDF is ready for the web. `qpdf linearization show` prints its hint tables
- `qpdf xref list`, `qpdf object show`, and `qpdf object stream` show the low-level structure, to debug a PDF

## Change a PDF

Each command that changes a PDF writes a new file with `-o` and keeps the input. Run it with `--dry-run` first. It refuses to replace a file that exists without `--force`.

- To merge PDFs, or to take some pages from them, use `qpdf pages select`, with one `--range` per file
- To split a PDF into files of one or more pages, use `qpdf pages split`
- To rotate pages, use `qpdf pages rotate`. Its `--flatten` turns the rotation into the content, for viewers that ignore it
- To stamp a watermark or a letterhead, use `qpdf pages overlay` or `qpdf pages underlay`
- To protect a PDF, use `qpdf encryption add` with `--bits 256`. To open it for good, use `qpdf encryption remove`. `qpdf encryption copy` takes the encryption of another PDF
- To attach a file, use `qpdf attachment add`. `qpdf attachment remove` and `qpdf attachment copy` remove or copy attachments
- To number pages as i, ii, then 1, use `qpdf labels set`. `qpdf labels remove` removes the labels
- To make a PDF smaller, use `qpdf images optimize`, then `qpdf rewrite --object-streams generate --recompress-flate`
- To make a PDF fast on the web, use `qpdf rewrite --linearize`
- To repair a damaged PDF, use `qpdf rewrite`. Its warnings say what qpdf repaired
- To fix forms that show no value, use `qpdf appearances generate`. To print annotations into the page, use `qpdf annotations flatten`
- To remove the form, the metadata, or the tags, use `qpdf form remove`, `qpdf metadata remove`, or `qpdf structure remove`
- To change objects by hand, use `qpdf json export --faithful`, edit the JSON, then `qpdf json update` or `qpdf json import`

## Passwords

A password never goes in a flag. Write it on the first line of a file, then pass that file, such as `--password-file pw.txt` for the input. `qpdf rewrite --in-place` replaces the input, and needs `--force`.
