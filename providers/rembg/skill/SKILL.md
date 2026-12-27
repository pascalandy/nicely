---
name: rembg
description: Remove the background of one image, refine fine edges, or save a foreground mask with a local U²-Net model.
---

# rembg

Use rembg 2.0.98 with the CPU and CLI extras. Processing is free and local. No account or key is needed. Supply a trusted U²-Net ONNX file already on disk. The default is `models/u2netp.onnx` relative to your working directory. Use `--model` to select another file such as `models/u2net.onnx`. No model is downloaded.

- Use `ncly rembg remove` for a transparent PNG cutout
- Use `ncly rembg mask` to save a grayscale mask with white foreground and black background
- Use `ncly rembg fine` to request alpha matting around hair and other fine edges

Choose a single still image. Inspect the result before use. The model may miss the subject.

Use a complete JPEG, PNG or single-frame GIF. Animated PNGs and GIFs are refused. A dry run checks that the local `.onnx` file is readable. Only execution loads the weights and checks whether the model works with U²-Net. If you get `RUNTIME`, check the weights and output folder.

If a cold Numba cache causes `CHECK_TIMEOUT`, run `NUMBA_DISABLE_JIT=1 ncly doctor rembg --json`. The image commands already disable JIT compilation.
