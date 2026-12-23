---
name: avifenc
description: Encode a local JPEG, PNG, or Y4M image to AVIF, as one still, a grid, a progressive image, or a layered image.
---

# AVIFENC

avifenc is a local, free command line encoder from libavif. It needs no account or key. Version 1.4.2 or newer is required.

- Use `ncly avifenc encode` to write one AVIF from one local image, with `--quality` for color, `--speed` for the encoder, or `--lossless`
- Use `--target-size` with no quality option to aim at a file size in bytes
- Use `ncly avifenc grid` to split one image into `--grid COLUMNSxROWS` cells in one AVIF
- Use `ncly avifenc progressive` to write an AVIF that renders progressively from one image
- Use `ncly avifenc layered` to write one AVIF from two to four `--layer` images
- Every command stages and decodes its AVIF output with `avifdec` before publication, and verifies lossless 8-bit PNG pixels.
- Every command keeps inputs unchanged and requires `--force` to overwrite an existing output; use `--dry-run` first.
