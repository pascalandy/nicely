---
name: jpegoptim
description: Make a local JPEG photo smaller without losing quality, compress it to a quality or a file size, remove its metadata such as GPS and camera data, make it progressive or baseline, or estimate the savings.
---

# jpegoptim

jpegoptim is a local, free program for JPEG files. It needs no account or key. Version 1.5.7 or newer is required.

- Use `ncly jpegoptim estimate` to learn what a lossless pass would save, without writing a file
- Use `ncly jpegoptim optimize` to make a photo smaller with the same pixels, metadata, and HDR data
- Use `ncly jpegoptim compress` when a smaller file matters more than exact pixels. Give either a quality or a file size
- Read `target_met` after a size request, because jpegoptim only comes close to the size
- Use `ncly jpegoptim strip` to remove private metadata, such as the GPS position, before sharing a photo
- Read the warning of `strip`. Without its Exif or color profile, a photo can show rotated or with other colors
- Use `ncly jpegoptim convert` to make a photo progressive for the web, or baseline for an old device

Each command reads one file and writes another one, so call it once per photo. The input never changes.
When no gain is possible, `optimize` and `compress` write a copy and answer `optimized: false`.
A damaged JPEG is refused, never repaired.
Use the ImageMagick or GraphicsMagick provider to resize, rotate, or change the format of an image.
