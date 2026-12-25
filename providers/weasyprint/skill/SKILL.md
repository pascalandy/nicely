---
name: weasyprint
description: Print a local HTML page with its CSS and images to a PDF file, such as an invoice, a report, or a ticket. Embed attachments in it, keep its form fillable, tag it for screen readers, or make it declare PDF/A, PDF/UA, or PDF/X.
---

# WeasyPrint

WeasyPrint is free and local. It needs no account or key. Version 70.0 or newer is required.

- Use `ncly weasyprint render` when you have or can write an HTML file and need a PDF. Page size, margins, headers, and page numbers come from CSS, with `@page`
- WeasyPrint runs no JavaScript. A page that builds its content with scripts comes out empty or incomplete, so save the final HTML first
- Nothing loads from the web. A page with web images, styles, or attachments gives `WEASYPRINT_RESOURCE_REMOTE`: save them next to the page. A link that a reader clicks stays in the PDF
- A missing or damaged image, stylesheet, font, or attachment gives `WEASYPRINT_RESOURCE_MISSING`. A web font counts there too. WeasyPrint alone would drop it and report success
- The check for damage finds a PNG, JPEG, or GIF file that is cut, and a PNG with a wrong checksum. It reads only the files that the page or its CSS names
- The check does not see a cut TIFF, or other damage in a JPEG or GIF
- The check does not read an image in an SVG file, an SVG `<image>`, a `data:` address, or a page with `<base>`. Look at the PDF then
- `missing_resources` is a minimum. With several problems on one page, correct them and run the command again
- Print only pages that you trust. A page can place any file that you can read in its PDF, such as with a link to an attachment
- `other_warnings` counts smaller losses that do not stop the command, such as unknown CSS or a character that no font has. When it is not 0, look at the PDF before you use it
- With a form, hide its buttons with CSS when it uses the method post or has no action. WeasyPrint breaks the PDF there, so the command answers `WEASYPRINT_INPUT_INVALID`
- With `form_fields` at 0 after a request for a form, the page holds no form field
- A variant makes the PDF declare a standard, and does not prove it. When a client asks for a conforming file, check it with a validator, such as veraPDF
- PDF/UA and the levels `a` of PDF/A need a `lang` attribute on the page and an alt text on each image. Without them, the command answers `WEASYPRINT_INPUT_INVALID`
- For attachments in an archive, choose `pdf/a-3b`. PDF/A-1 holds none, and PDF/A-2 only PDF files
- An existing output needs `--force`, so run `--dry-run` first. It makes and checks the whole file, but saves nothing
