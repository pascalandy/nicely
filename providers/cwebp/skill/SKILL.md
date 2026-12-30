---
name: cwebp
description: Encode a local still image as WebP, estimate size, measure distortion, inspect a block map, or dump reconstructed planes.
---

# cwebp

`cwebp` wraps local, free `cwebp` and `dwebp` 1.6.0+ from `libwebp-utils` (Arch) or `webp` (Homebrew). No key or account is needed.

- Use `ncly cwebp encode` to write a WebP file from a local still PNG, JPEG, TIFF, PGM, PPM, PAM, WebP, or raw YUV image.
- Use `ncly cwebp estimate` to check default encoded byte size and PSNR without writing a file.
- Use `ncly cwebp dump` to save reconstructed YUV planes as a PGM image.
- Use `ncly cwebp map` to inspect encoder macroblock maps (modes 1 to 6) without writing a file.
- Use `ncly cwebp psnr`, `ncly cwebp ssim`, or `ncly cwebp lsim` to measure default-setting distortion against the input.
- Run `ncly describe cwebp <command> --json` for each command's flags, limits, and result schema.
- Preview writes with `--dry-run` first, and pass `--force` only to replace an existing regular output file.
