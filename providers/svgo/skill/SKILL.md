---
name: svgo
description: Optimize SVG drawings, inspect a folder of optimized icons, make SVG data URIs, or list SVGO plugins.
---

# SVGO

SVGO 4.1.0 requires Node.js (tested with 26.15.1) and runs locally for free without an account. It uses its default plugins and ignores project configuration. Optimization can remove IDs and metadata. It does not sanitize untrusted drawings.

Use `optimize` to save a smaller copy of one drawing. Preview the write first. Choose a separate destination and confirm before replacing it.
Use `folder` to get the optimized SVG text and path for each drawing without changing any files. It skips symbolic links and matches exclusions against filenames. Use `optimize` to save individual results.
Use `uri` for a base64 data URI to embed in a page.
Use `plugins` to discover the plugins in the installed version.
