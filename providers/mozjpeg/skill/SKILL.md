---
name: mozjpeg
description: Encode a JPEG, reduce its size, rotate, flip, transpose, crop, convert to grayscale or gray out an area.
---

# MozJPEG

Use MozJPEG 4.1.5 or newer. Put its bin directory first on PATH, including for a keg-only Homebrew install. Check that the version banners of cjpeg and jpegtran say mozjpeg.

- Use encode for PPM, PNG, BMP or Targa images. Quality ranges from 0 to 100
- Use optimize for an existing JPEG. It drops extra markers if the new JPEG is smaller. Otherwise it copies the original, including its metadata
- Use rotate for clockwise quarter turns, flip for a mirror image or transpose to exchange axes. Imperfect edge transforms fail
- Use crop to keep a rectangle or wipe to gray it out. Start at a multiple of 16 on each axis. End a wipe on a multiple of 16 or at the image edge. Inspect the result before sharing
- Use grayscale to discard color

Successful writes report the IEEE CRC-32 checksum of the published JPEG in `crc32`.

Plan the write with --dry-run first. Choose a distinct output and use --force only to replace an existing file.
