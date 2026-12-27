---
name: darktable-cli
description: Export one photo with darktable edits, maximum dimensions and an output colour profile.
---

Use `ncly darktable cli export` for a local DNG, TIFF, JPEG or PNG when you want a JPEG or PNG copy. It is free and needs no account.
RAW support is limited to DNG. Trials used uncompressed Bayer DNG and RGB TIFF. Other camera RAW formats and BigTIFF are unsupported. The dry run checks strip or tile bounds. Rendering and decoding compressed data still depend on darktable.
Supply a darktable version 5 XMP history explicitly to apply edits. The export ignores neighbouring sidecars, named styles and the desktop library.
The size limits preserve proportions without enlarging the photo. Choose SRGB for the web or ADOBERGB for an Adobe RGB workflow.
The export can carry photo metadata and edit history. Check them before sharing.
