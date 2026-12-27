---
name: resvg
description: Render SVG pages or individual objects as PNG, measure drawing and object bounds, profile rendering, or list fonts.
---

# resvg

resvg 0.51.0 runs locally for free without a key or account. Use trusted SVG files since they can reference local images.

- Use `ncly resvg render` to size a page, apply CSS or choose a language or background. Choose one of width, height and zoom
- Use `ncly resvg drawing` to crop away empty margins
- Use `ncly resvg object` to extract an ID at its own size or `ncly resvg page` to keep it in position on the original canvas
- Use `ncly resvg bounds` for the drawing rectangle including strokes and filters, or `ncly resvg objects` for individual IDs
- Use `ncly resvg fonts` to check generic family mappings and available faces
- Use `ncly resvg profile` to write a PNG and measure reading, XML parsing, SVG parsing, rendering and saving in milliseconds, in that order

Dry runs render and check a private PNG. A warning from resvg stops publication.
