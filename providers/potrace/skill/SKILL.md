---
name: potrace
description: Trace a black and white bitmap, such as a logo, a signature, or a scan, into an SVG, EPS, PDF, DXF, GeoJSON, or GIMP path file, trace several bitmaps into one PDF or PostScript document, and redraw a bitmap as a smooth gray image.
---

# potrace

potrace is free and local. It needs no account or key. Version 1.16 or newer is required.

- Use `ncly potrace trace` for one image. Choose SVG for the web and most editors, EPS or PDF for print, DXF for a cutter, and `gimppath` for a path in GIMP
- Use `ncly potrace pages` to put one or more images on the pages of a PDF or PostScript file. The page size `image` gives each PDF page the size of its image
- Use `ncly potrace smooth` to enlarge a jagged bitmap into a gray image with soft edges, when a vector file does not fit
- The input is PBM, PGM, PPM, or BMP. Convert a PNG or JPEG first, for example with ImageMagick
- The trace has one color. Photos lose their shades, so raise or lower `--threshold` until the shapes look right
- `shapes` counts the closed outlines, holes included. With `shapes` at 0, the drawing is empty: change `--threshold` or `--speckle`
- A light drawing on a dark ground needs `--invert`
- Enclosed white parts are transparent holes, unless `--opaque` or `--fill-color` paints them. An XFig file always paints them
- `width` and `height` describe the whole drawing or page, margins included. `unit` says whether they are points or pixels
- A truncated file, or one with several images for one drawing, is refused. potrace alone would drop the rest and report success
- An existing output needs `--force`, so run `--dry-run` first. It traces the image and gives the same counts, but saves nothing
