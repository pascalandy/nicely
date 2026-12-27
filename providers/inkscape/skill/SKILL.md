---
name: inkscape
description: Render or measure SVG drawings, isolate an object, remove metadata or unused definitions, turn text into paths, or import a PDF page.
---

# Inkscape

Inkscape 1.4.4 runs locally for free without an account or key. Use self-contained drawings. A drawing that names another file or a web address is refused, because Inkscape would leave it out without an error. Embedded styles and base64 images are accepted. `outline` leaves hidden text and text in definitions as text. It refuses a drawing where a style rule hides a text. Fonts affect text outlines.

- Use `ncly inkscape render` to render an SVG drawing as a PNG image
- Use `ncly inkscape vector` to export an SVG drawing to PDF, PS, EPS, EMF or WMF
- Use `ncly inkscape plain` to remove editor metadata from an SVG drawing
- Use `ncly inkscape outline` to turn SVG text into paths
- Use `ncly inkscape object` to render one SVG object alone as a PNG image
- Use `ncly inkscape page` to convert one PDF page to plain SVG
- Use `ncly inkscape bounds` to list SVG object IDs and bounding boxes in user units
- Use `ncly inkscape clean` to remove unused SVG definitions and editor metadata

Use one positive integer for PNG width, height or resolution, up to 100000. Choose the vector format by filename extension. PDF export uses version 1.4. Page import requires a PDF that passes the SDK structural check. Missing font configuration can change glyphs, so check fonts before converting text.
