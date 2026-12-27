---
name: gifski
description: Make an animated GIF of high quality from a local video, a screen recording, or numbered PNG images, and control its size, speed, repeats, and file size.
---

# gifski

gifski is a free, local GIF encoder. It needs no account or key. Version 1.34.0 or newer of `gifski` is required. `convert` also needs `ffprobe`, which comes with FFmpeg.

- Use `ncly gifski convert` to turn a video or a screen recording into a GIF
- An empty video fails with `GIFSKI_VIDEO_INVALID` before the program reads it
- Use `ncly gifski animate` to turn 2 PNG images or more into a GIF. The images need one size. They are sorted by name unless you ask to keep your order
- A GIF is large. To get a smaller file, reduce the width first, then the frame rate, then the quality
- Run `--dry-run` first. It makes the same GIF in a temporary folder, so `expected_bytes` lets you compare settings. It takes as long as the real run
- A GIF never shows more than 50 frames per second, so a higher rate is refused
- gifski never enlarges a frame, and it joins equal frames. So `frames` can be lower than the number of images, while `duration_ms` stays right
- `fixed_color_used` is false when no palette holds the color that you asked for
- For a GIF from a part of a video, trim the video first with another tool, such as `ncly ffmpeg`
- `GIFSKI_VIDEO_ROTATED` means that the video is stored on its side, as phones do. Encode it again with `ncly ffmpeg convert`, which turns the picture, then convert the new file
- gifski ignores the shape of the pixels. When a video has pixels that are not square, give both `--width` and `--height`
- A GIF as the input keeps its own frames, so `--fps` is refused. `--fast-forward` works
- `GIFSKI_VIDEO_INVALID` means that FFmpeg reports a lost part, or that gifski cannot read the video. FFmpeg says nothing about some damage, and the GIF is then shorter than the video. Check an incomplete download first with `ncly ffmpeg verify`, or compare `duration_ms`
- The input never changes. An existing output needs `--force`
