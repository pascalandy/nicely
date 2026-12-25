---
name: graphicsmagick
description: Convert an image to another format, resize, crop, rotate, or clean up photos, change many images at once, put a logo on a photo, lay images out in a grid, join images in a row or an animated GIF, take a frame out of a GIF, compare two images, or read the size and the colors of an image.
---

# graphicsmagick

GraphicsMagick is free and local. It needs no account or key. Version 1.3.49 or newer is required.

- Use `ncly graphicsmagick convert` for one image: its format, its size, its look, or one frame of an animation
- Use `ncly graphicsmagick mogrify` for the same changes on many images. It writes to a folder, or replaces the originals with `--in-place --force`. Nothing keeps the originals then
- Use `ncly graphicsmagick combine` to join images in a row or a column, or to average or stack them. It also makes an animated GIF, or a TIFF with several pages
- Use `ncly graphicsmagick composite` to put a logo or a watermark on an image, and `ncly graphicsmagick montage` for a contact sheet
- Use `ncly graphicsmagick compare` for a number, such as in a visual test, and `ncly graphicsmagick difference` for an image that shows the changes. Both need two images of the same size
- Use `ncly graphicsmagick identify` for facts about an image. Two images with the same `signature` have the same pixels
- Use `ncly graphicsmagick benchmark` or `ncly graphicsmagick time` to measure a conversion on this machine, and `ncly graphicsmagick list` for the color names, formats, and limits of the installed `gm`
- Use `ncly graphicsmagick batch` or `ncly graphicsmagick conjure` when a script already exists

## Before a call

- The flags of `convert` and `mogrify` apply in a fixed order, which `ncly describe graphicsmagick convert --json` shows. For another order, use a batch script
- An existing output needs `--force`, so run `--dry-run` first. It makes and checks every image, but saves nothing
- The images are PNG, JPEG, GIF, TIFF, BMP, WebP, PBM, PGM, and PPM. For HEIC and AVIF use `ncly libheif`, for SVG `ncly librsvg`, and for PDF `ncly ghostscript`
- For a photo, add `--auto-orient`. Only a JPEG file keeps the orientation tag, so another format shows the photo on its side
- `--strip` removes the camera data and the location of a photo. Without it, most formats keep them
- JPEG, PBM, PGM, and PPM have no transparency, and clear parts turn dark. For a white ground, add `--background white` and `--extent` with the size of the image
- A CMYK image comes out in RGB. An animated WebP file, and an image that `gm` warns about, give `GRAPHICSMAGICK_IMAGE_INVALID`
- `lossless` tells whether the file holds the exact pixels of the result. It is false for a JPEG file, and for a format that drops the transparency or the colors

## Scripts

- A batch script holds one `convert`, `composite`, or `montage` line per image, such as `convert a.png -resize 50% b.jpg`. The options are those of `gm` for the flags of these commands, in the order that you write. A line can read an image that an earlier line writes
- In a `montage` line, write the options before the images. `gm` reads them in order, and resizes the images instead of the tiles otherwise
- An MSL script holds one `image` element, or a `group` of them. An `image` starts with `read`. It then takes `resize`, `scale`, `sample`, `crop`, `shave`, `rotate`, `border`, `blur`, `sharpen`, `gamma`, `solarize`, `flip`, `flop`, `trim`, `normalize`, `equalize`, `enhance`, `despeckle`, `minify`, `magnify`, and `write`
- Everything else in a script gives `GRAPHICSMAGICK_SCRIPT_INVALID`, because `gm` could read or write other files with it
- All images of a script are made and checked before the first one is saved
