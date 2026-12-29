---
name: oxipng
description: Make PNG and APNG images smaller without a visible change, one file, many files, or a whole folder, remove their metadata, and estimate the saving first.
---

# oxipng

Use `ncly oxipng` when the images must stay PNG. For a photo that can change its format, a JPEG, AVIF, or JPEG XL provider saves more.

## Choose a command

- `ncly oxipng estimate` answers "how much would I save?" for files or folders, and writes nothing
- `ncly oxipng optimize` writes a smaller copy of one image
- `ncly oxipng export` writes smaller copies of many images into one existing folder. A suffix lets the copies sit beside the originals
- `ncly oxipng replace` changes the originals. Nothing keeps the old files, so try it first with `--dry-run --force`, which changes nothing

## Know the effects

- By default every pixel, every animation frame, and the metadata stay. The answer lists the chunks that remain in `metadata` and the ones that went in `removed`
- A photo can hold its place and its author in `eXIf` or `tEXt`. Remove them before you publish it. The safe strip mode keeps color profiles and pixel density, but it drops `gAMA` and `cHRM`
- Alpha optimization, 16-bit scaling, and the strip mode `all` on an animation can lose data. Use them only when the user agrees. `lossless` is `false` when the result differs
- Bytes after the end of a PNG go when the file changes. `trailing_removed` counts them. A phone or a game can keep data there
- A content credential, the chunk `caBX`, never survives a change
- The provider compares every pixel, and writes nothing when oxipng damages an image. `estimate` does not compare pixels
- A dry run does the full work privately, so it gives the exact sizes and takes as long as the run
- Interlacing makes a file larger. Turn it on only when a page needs a progressive display

Run `ncly describe oxipng optimize --json` (or another subcommand) for flags and result schemas.
