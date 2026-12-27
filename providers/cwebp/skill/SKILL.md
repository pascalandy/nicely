---
name: cwebp
description: Encode a local still image as WebP, estimate size, measure distortion or inspect a block map or reconstructed planes.
---

# cwebp

Use cwebp and dwebp 1.6.0 or newer from libwebp-utils (Arch) or webp (Homebrew). No key is needed.

- Run `ncly cwebp encode in.png out.webp --quality 80 --dry-run` first. Remove `--dry-run` to write. Use `--force` only to replace a regular output
- Use PNG, JPEG, TIFF, PGM, PPM, PAM or still WebP. For raw planar YUV 4:2:0 give `--yuv 640,480` to encode
- Crop with `--crop 0,0,640,480` before `--resize 320,240`. Use `--blend ffffff` for white or `--no-alpha` to drop alpha. Metadata is stripped unless selected with `--metadata`
- Choose `--lossless` for lossless compression of decoded pixels or `--near-lossless 60` for preprocessing. Transparent RGB and high bit depths may change
- At default settings, `estimate` reports bytes and PSNR. Use `psnr`, `ssim` or `lsim` for total distortion scores, or `map in.png 1` for a block map (types 1 to 6)
- Use `dump in.png planes.pgm --dry-run` before saving reconstructed planes. A dry run encodes without writing. Execution verifies the staged output before publishing
