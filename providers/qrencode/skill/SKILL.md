---
name: qrencode
description: Make a QR Code or a Micro QR Code from a link, a text, or a file, as a PNG, SVG, EPS, or XPM image or as terminal text, and split long data over several linked QR Codes.
---

# qrencode

qrencode is free and local. It needs no account or key. Version 4.1.1 or newer is required.

- Use `ncly qrencode encode` for an image that phones scan. Choose SVG or EPS for print, and `--level H` when a logo or dirt may hide a part
- Use `ncly qrencode show` to print a code in a terminal. The default `utf8` style suits a dark terminal, and `utf8-inverted` a light one. The `ansi` styles set their own colors
- Use `ncly qrencode micro` only for a few characters and a reader known to support Micro QR. Most phones do not
- Use `ncly qrencode split` only for a reader that joins structured symbols. For most readers, a link to the data works better
- Pass a password, such as one of a Wi-Fi code, with `--input`. Other users of the machine can see `--text` in the process list
- `--input` encodes the exact bytes of the file, its last newline included. `--ignore-case` changes the text to upper case
- `symbol_version` can be larger than the requested version, unless `--strict-version` is set
- A `contrast_ratio` under 4, or a light foreground on a dark background, may not scan. Keep the default margin too
- Each image is compared with a second drawing before it is saved. No reader decodes it, so scan the first code of a print run
- An XPM image differs from the raw output of qrencode, which closes the XPM array too early. The provider repairs that
- An existing output needs `--force`, so run `--dry-run` first. A new `split` with fewer images leaves the old higher numbers in place
