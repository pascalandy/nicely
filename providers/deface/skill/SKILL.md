---
name: deface
description: Blur, black out, pixelate, or replace detected faces in a local PNG or MP4, or draw detection scores.
---

# Deface

Use `ncly deface mask` to make one review copy at a new path. Deface 1.5.0 runs locally for free without an account or key.

**A human must review every output before sharing. Undetected faces may remain visible.** Inspect every frame, including transitions and reflections.
Audio and EXIF can identify people. Both are dropped by default. Retain them only when needed.
EXIF can include an unmasked thumbnail. Even a changed image can contain identifiable faces.

- Use blur for a soft mask, solid for black regions, mosaic for pixelation or image for a replacement RGB PNG
- Use boxes for rectangular blur. Lower the threshold to catch more faces at the cost of more false detections
- Use scores to inspect detections. The none filter leaves faces visible. Scores near the top edge can fall outside the frame
- Use one 8-bit RGB PNG up to 16 megapixels or one self-contained H.264 MP4 with optional AAC audio per call
- Keep each file under 128 MiB. Use lowercase extensions and the same format for input and output
- Read `changed_pixels` as a pixel difference count for PNG. For video it is -1. Neither value counts faces

The video check compares container structure, sample sizes, frame counts and track presence. It cannot certify playback or identity protection.
