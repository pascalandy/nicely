---
name: mat2
description: Inspect and remove metadata in PNG images, CSS stylesheets and flat ZIP archives.
---

# mat2

Local and free. No account is needed.

- Use `formats` for the installed tool's full list and `dependencies` to see missing helpers. The provider accepts one PNG, UTF-8 CSS or flat ZIP containing CSS and optional .bin, .dat or .zzz files. Use simple ASCII names and at most 256 entries, 16 MiB and 4 megapixels
- Use `show` to inspect detectable metadata. Its report can contain sensitive text
- Use `clean` to save a separate copy. Unknown ZIP members stop cleaning by default. Omit discards those files and keep can leak their metadata
- Use `lightweight` for a PNG when you want to retain the original pixel encoding. Metadata may remain
- Use `inplace` only to replace the original without a backup. Preview writes first and inspect the result before sharing. Cleaning cannot guarantee anonymity
