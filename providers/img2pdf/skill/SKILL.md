---
name: img2pdf
description: Combine photos, scans, or screenshots into one PDF without quality loss, make a printable PDF from images, or make a PDF/A document from scans.
---

# img2pdf

img2pdf is free and local. It needs no account or key. Version 0.6.3 or newer is required.

- Use `ncly img2pdf convert` to put images in one PDF. The output comes first, then the images in the order of the pages
- Use `ncly img2pdf archive` for a PDF/A-1b document, which an archive or a public office can ask for. It needs an RGB profile of ICC version 2, such as `/usr/share/color/icc/colord/sRGB.icc`. No PDF/A validator checks the result, so run one when the recipient demands proof
- PDF/A-1b allows no transparent, JPEG 2000, 16-bit, or CMYK image. Such an image gives `IMG2PDF_ARCHIVE_UNSUITABLE`
- JPEG and JPEG 2000 files go into the PDF byte for byte, and `copied_images` counts them. Other images keep each pixel, so a PDF of large PNG files stays large. To shrink it, make the images smaller first
- Without a size, a page is as large as its image. For print, give a page size, a border, and automatic orientation
- An animation or a multipage TIFF image gives one page per frame. An animated PNG gives only its first frame, so the command asks you to accept that
- `width` and `height` describe the first page in points, as a viewer shows it. A page size applies before the rotation, so a turned photo on an A4 page can show a landscape page
- A cut or damaged image gives `IMG2PDF_IMAGE_INVALID` and names the file. img2pdf alone would report success for many of them. A few changed bytes can still pass when the image decodes, so look at the PDF of a doubtful file
- Save a transparent or animated WebP image, or an icon, as an RGBA PNG first. A transparent GIF or PNG with a small palette needs it too, and the answer names it
- A photo file can hold a second image, such as the HDR map of a phone or the other eye of a 3D camera. It gives a page of its own, so check `pages`, or add `--first-frame-only`
- The PDF holds no searchable text. For that, use `ncly tesseract pdf`. To merge existing PDF files, use `ncly qpdf`
- An existing output needs `--force`, so run `--dry-run` first. It makes and checks the whole PDF, but saves nothing
