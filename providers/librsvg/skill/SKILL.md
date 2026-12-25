---
name: librsvg
description: Convert an SVG file to a PNG image at any size, put SVG files on the pages of a PDF or PostScript document, make an EPS file, extract one object of an SVG file, or turn an SVG file into plain shapes.
---

# librsvg

librsvg is free and local. It needs no account or key. Version 2.63.4 or newer is required.

- Use `ncly librsvg render` for a PNG image, such as an icon or a preview. The ground stays transparent unless you choose a background color
- Use `ncly librsvg pages` for print or for a report. Several SVG files give one page each in a PDF or PostScript file. EPS and the formats `pdf1.4` to `pdf1.7` take one file
- Use `ncly librsvg flatten` when another program draws an SVG file wrongly. It turns text into outlines, applies the styles, and drops the ids and the structure. The result is hard to edit, so keep the source
- A width alone keeps the proportions. With both a width and a height, the drawing stretches unless you ask to keep the aspect ratio
- An image or stylesheet that the drawing links loads only from the folder of the SVG file or below it. A missing file, a file without read permission, a damaged image, or a stylesheet that is not UTF-8 gives `LIBRSVG_RESOURCE_MISSING`. rsvg-convert alone would drop it and report success
- One loss stays silent: a file of an `xi:include` element without read permission. rsvg-convert names it nowhere
- `broken_references` and `ignored_rules` count smaller losses that do not stop the command. When one is not 0, look at the result before you use it
- With `visible_pixels` at 0, the image is fully transparent. The drawing is empty, or it lies outside the page
- Nothing loads from the network. A drawing that links a web image needs a local copy of it
- `width` and `height` describe the first page. PDF and PostScript use points, and PNG uses pixels. For EPS they give the box around the drawing, in whole points
- An existing output needs `--force`, so run `--dry-run` first. It makes and checks the whole file, but saves nothing
