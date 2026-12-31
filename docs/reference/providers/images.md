# Image providers

Which image providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `avifenc` | external | `avifenc`, `avifdec` | none | none | Encode local JPEG, PNG, and Y4M images to AVIF as a still, grid, progressive, or layered image | Distilled; verified with `just distill verify` |
| `cjxl` | external | `cjxl`, `djxl` | none | none | Encode local images to JPEG XL, transcode a JPEG losslessly, and benchmark an encode | Distilled; verified with `just distill verify` |
| `cwebp` | external | `cwebp`, `dwebp` | none | none | Encode WebP, estimate size, measure distortion, inspect blocks and dump YUV planes | Distilled; verified with `just distill verify` |
| `darktablecli` | external | `darktable-cli` | none | none | Use `darktablecli export` to export a JPEG or PNG with darktable XMP edits, size limits and a colour profile | Distilled; verified with `just distill verify` |
| `deface` | external | `deface` | none | none | Mask faces in PNG or MP4, draw scores and optionally retain audio or EXIF | Distilled; verified with `just distill verify` |
| `eagle` | external | none | none | none | Describe Eagle images with a local LM Studio vision model, preserving tags and resuming each item | Established ([spec](../../../providers/eagle/spec.md)) |
| `exiftool` | external | `exiftool`, `perl` | none | none | Read, change, copy, and remove the metadata of photos, videos, and documents with ExifTool | Distilled; verified with `just distill verify` |
| `gifsicle` | external | `gifsicle` | none | none | Edit GIF images and animations, make them smaller, and take out or join their frames | Distilled; verified with `just distill verify` |
| `gifski` | external | `gifski`, `ffprobe` | none | none | Make animated GIF files of high quality from PNG images or a local video | Distilled; verified with `just distill verify` |
| `gphoto2` | external | `gphoto2` | none | none | Discover cameras and ports, transfer and delete files and manage folders with Directory Browse | Distilled; verified with `just distill verify` |
| `graphicsmagick` | external | `gm` | none | none | Convert, change, compare, and combine images with GraphicsMagick | Distilled; verified with `just distill verify` |
| `imagemagick` | external | `magick` | none | none | Convert, change, compare, and combine images with ImageMagick | Distilled; verified with `just distill verify` |
| `jpegoptim` | external | `jpegoptim` | none | none | Make local JPEG files smaller, remove their metadata, and change their layout | Distilled; verified with `just distill verify` |
| `libheif` | external | `heif-dec` | none | none | Convert HEIC, HEIF, and AVIF images, and take out their frames, tiles, depth maps, and metadata | Distilled; verified with `just distill verify` |
| `mozjpeg` | external | `cjpeg`, `jpegtran` | none | none | Encode, optimize, rotate, flip, transpose, crop, gray out regions or convert JPEGs to grayscale | Distilled; verified with `just distill verify` |
| `oxipng` | external | `oxipng` | none | none | Make PNG images smaller without a change to their pixels, one by one or a whole folder | Distilled; verified with `just distill verify` |
| `pastel` | external | `pastel` | none | none | Convert colors, build palettes and simulate color blindness | Distilled; verified with `just distill verify` |
| `phockup` | external | `phockup`, `exiftool`, `perl` | none | none | Preview or copy photos and videos into dated folders | Distilled; verified with `just distill verify` |
| `pngquant` | external | `pngquant` | none | none | Make local PNG images smaller with a palette and a limit on the loss of quality | Distilled; verified with `just distill verify` |
| `rembg` | external | `rembg` | none | none | Remove a background, refine edges or save a mask with a local U²-Net model | Distilled; verified with `just distill verify` |
