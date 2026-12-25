---
name: pngquant
description: Make a local PNG image smaller by reducing its colors, such as a logo, an icon, or a screenshot, with a limit on the loss of quality.
---

# pngquant

pngquant is a free, local, lossy PNG compressor. It needs no account or key. Version 3.0.3 or newer of `pngquant` is required.

- Use `ncly pngquant compress` when the file must stay a PNG and a small loss is acceptable. Transparency stays. It suits flat images, such as logos, icons, and screenshots
- For a photo, another format such as JPEG or AVIF is usually smaller
- Run `--dry-run` first. It makes the same image in memory, so `expected_bytes` lets you compare settings before any write. It also gives the refusals of the real run
- For an automatic job, set `--min-quality` and `--only-if-smaller`. `PNGQUANT_QUALITY_TOO_LOW` and `PNGQUANT_NOT_SMALLER` then mean that the original is the better file. Keep it
- `quality` in the answer is what pngquant measured. The fastest speeds measure none, so the key is absent
- pngquant loses some metadata, such as an Exif orientation, even without `--strip`. When `metadata_dropped` is not 0, check that the image still shows the right way up
- An animated PNG is refused, because only its first frame would stay
- Each call converts one image to a new path, and the input never changes. An existing output needs `--force`
