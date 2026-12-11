---
name: editly
description: Compose and render videos or animated GIFs from video clips, images, title screens, background audio, transitions, or JSON5 edit specs.
---

# editly

editly runs locally with open access and needs no account, key, or payment.

Use `ncly editly compose` to assemble a video or animated GIF directly from clips.
Each clip can be a local video, a local image, a `title:<text>` screen, or a remote image URL.

Use `ncly editly render` to build a multi-layer video or GIF from a JSON or JSON5 edit spec.
Run it with `--dry-run` first to validate the JSON5 structure, referenced files, and overwrite safety.

Use `ncly editly status` or `ncly doctor editly` to verify Linux display and headless `xvfb-run` readiness.
