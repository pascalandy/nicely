---
name: cjxl
description: Encode a local PNG, APNG, GIF, JPEG, or PPM image to JPEG XL, shrink a JPEG losslessly, or measure the size and speed of an encode.
---

# cjxl

cjxl is the free, local JPEG XL encoder of libjxl. It needs no account or key. Version 0.13.0 or newer of `cjxl` and `djxl` is required.

- Use `ncly cjxl transcode` for a JPEG that must stay recoverable. The file is usually smaller, and the same JPEG can be rebuilt byte for byte. A JPEG of a few kB can grow, so compare `input_bytes` with `bytes_written`
- Use `ncly cjxl encode` to write the pixels of any supported image. `--quality` or `--distance` sets the loss, and `--distance 0` is lossless
- Encoding a JPEG with `encode` loses quality again, even at the defaults. Prefer `transcode` for it
- Use `ncly cjxl benchmark` to compare sizes and speeds of settings before writing. A large size is rounded when `compressed_bytes_exact` is false
- `encode` and `transcode` decode the staged file with `djxl` before publication. `lossless_verified` is true only when the pixels of a PNG or the bytes of a JPEG were compared
- Inputs never change. An existing output needs `--force`, so run `--dry-run` first. The dry run encodes the image without a file, so it finds a damaged image too
