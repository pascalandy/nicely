---
name: libheif
description: Convert a HEIC, HEIF, or AVIF photo to JPEG, PNG, TIFF, WebP, or Y4M, save the frames of an image sequence, the tiles, the depth map, or the gain map of a photo, or take out its Exif or XMP metadata.
---

# libheif

libheif is free and local. It needs no account or key. Version 1.23.7 or newer is required.

- Use `ncly libheif convert` for an iPhone photo or an AVIF image that another program cannot open. Choose JPEG for sharing, and PNG or TIFF to keep every bit and the transparency
- A file with several images gives numbered files, such as `photo-1.jpg` and `photo-2.jpg`. Read `outputs` for the real paths
- Use `ncly libheif frames` for a `.heics` or `.avifs` sequence. Each stored frame comes once, without the repetitions of the playback. A long sequence fills the disk, so run `--dry-run` first
- `ncly libheif convert` on a sequence gives only its still image
- Use `ncly libheif tiles` to work on parts of a very large image. An image without tiles gives one file
- Use `ncly libheif auxiliary` for the depth map or the HDR gain map of a phone photo. The name of each file ends with its type
- Use `ncly libheif exif` and `ncly libheif xmp` for the raw metadata. JPEG, PNG, and WebP outputs of `convert` keep both already, but TIFF and Y4M drop them
- Use `ncly libheif item` for another embedded item when you know its content type. With several items of one type, only the last one is saved
- `LIBHEIF_PART_MISSING` means that the file is whole but lacks what you asked for. heif-dec alone would report success
- A cut file is refused, also when a part of the photo is still readable. heif-dec alone would fill the lost tiles with one color and report success
- When `lost_metadata` is not 0, the image is saved without a damaged metadata block
- One damage of a whole file stays silent. A changed byte inside the compressed image gives wrong pixels without an error, because the format has no checksum. Look at the result when the source is suspect
- `width`, `height`, `bit_depth`, and `alpha` describe the first file
- An existing output needs `--force`. A dry run decodes and checks every file, but saves nothing
- To write AVIF, use the `avifenc` provider
