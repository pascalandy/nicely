---
name: imagemagick
description: Convert an image to another format such as JPEG, WebP, AVIF, HEIC, or JPEG XL, resize, crop, straighten, or clean up photos, make a color transparent, change many images at once, put a logo on a photo, lay images out in a grid, join images in a row or an animation, split an animation or the color channels, draw a blank image or a gradient, compare two images, find a small image in a screenshot, or read the size and the colors of an image.
---

# imagemagick

ImageMagick is free and local. It needs no account or key. Version 7.1.2 or newer is required.

- Use `ncly imagemagick convert` for one image: its format, its size, its look, or one frame of an animation
- Use `ncly imagemagick mogrify` for the same changes on many images. It writes to a folder, or replaces the originals with `--in-place --force`. Nothing keeps the originals then
- Use `ncly imagemagick combine` to join images in a row or a column, to stack them, or to make an animation. It also joins color channels
- Use `ncly imagemagick split` for the reverse: each frame or each channel becomes a file
- Use `ncly imagemagick composite` to put a logo or a watermark on an image, and `ncly imagemagick montage` for a contact sheet
- Use `ncly imagemagick create` for a blank canvas or a gradient
- Use `ncly imagemagick compare` for a number, such as in a visual test, and `ncly imagemagick difference` for an image that shows the changes. Both need two images of the same size
- Use `ncly imagemagick find` for the place of a button or an icon in a screenshot. A large image takes long
- Use `ncly imagemagick identify` for facts about an image. Two images with the same `signature` have the same pixels
- Use `ncly imagemagick stream` when another program needs the bare pixel values
- Use `ncly imagemagick benchmark` to measure a conversion on this machine, and `ncly imagemagick list` for the names, formats, and limits of the installed `magick`
- Use `ncly imagemagick script` or `ncly imagemagick conjure` when a script already exists

`ncly graphicsmagick` does many of the same jobs. Choose `ncly imagemagick` for AVIF, HEIC, JPEG XL, animated WebP files, `split`, or `find`.

## Before a call

- The flags of `convert` and `mogrify` apply in a fixed order, which `ncly describe imagemagick convert --json` shows. For another order, use a script
- An existing output needs `--force`, so run `--dry-run` first. It makes and checks every image, but saves nothing
- For SVG use `ncly librsvg`, and for PDF `ncly ghostscript`. Text on an image is not available
- For a photo, add `--auto-orient`. Another format can lose the orientation tag, and show the photo on its side. HEIC and AVIF files always come out upright
- `--strip` removes the camera data and the location of a photo. Without it, most formats keep them
- JPEG, PBM, PGM, and PPM have no transparency. Add `--opaque --background white` for a white ground
- A CMYK image comes out in sRGB, without its ink profile. For print work, use a tool that follows color profiles
- An animated WebP file can hold fewer frames than its source. Neighbors that look alike become one frame with the time of both, and `lossless` is then false
- `lossless` tells whether the file holds the exact pixels of the result. It is false for a JPEG file, and for a format that drops the transparency or the colors
- In `compare`, read `identical` first. The best number is 0 for most metrics, but not for `PSNR`
- In `find`, `exact` is true when the pixels are the same. Otherwise `x` and `y` give the closest place, even when nothing looks alike. `found` is false when no place inside the image fits

## Scripts

- A script for `ncly imagemagick script` holds the words of a `magick` command, over as many lines as you want. `-read a.png -resize 50% -write b.jpg -delete 0--1` is one job, and the next one can follow
- The options are those of `magick` for the flags of `convert`, in the order that you write. A script also takes parentheses, `+clone`, `-composite`, `-append`, `+append`, `-flatten`, `-mosaic`, `-morph`, `-evaluate-sequence`, `-coalesce`, `-separate`, `-combine`, `-delay`, and `-loop`
- `-strip`, `-depth`, `-quality`, and `-interlace` apply to each later `-write`
- An MSL script holds one `image` element, or a `group` of them. An `image` starts with `read`, and `write` saves it
- Between them, it takes `resize`, `scale`, `sample`, `crop`, `shave`, `rotate`, `border`, `flip`, `flop`, `trim`, `minify`, and `magnify`. For the look, it takes `blur`, `sharpen`, `gamma`, `modulate`, `negate`, `solarize`, `normalize`, `equalize`, `enhance`, `despeckle`, `quantize`, `edge`, `swirl`, `charcoal`, and `strip`
- Everything else in a script gives `IMAGEMAGICK_SCRIPT_INVALID`, because `magick` could read or write other files with it
- All images of a script are made and checked before the first one is saved
