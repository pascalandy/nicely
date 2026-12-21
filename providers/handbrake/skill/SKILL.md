---
name: handbrake
description: Scan video files, transcode media to MP4, MKV, MOV, or WebM, configure audio passthrough, subtitles, and filters, run queues, or export presets.
---

# handbrake

HandBrakeCLI runs locally and needs no account, key, or payment.

Use `ncly handbrake scan` before encoding to inspect titles, chapters, audio tracks, and subtitles.

Use `ncly handbrake preset list` to discover built-in or imported presets.
Use `ncly handbrake preset export` to build preset JSON without writing a file.
Use `ncly handbrake preset write` to save a custom preset JSON file.
Choose a destination separate from every imported preset, even with `--force`. The dry run lists the pending file system operation.

Use `ncly handbrake encoder presets` and `ncly handbrake encoder tunes` to list encoder speed and tune options.
Use `ncly handbrake encoder profiles` and `ncly handbrake encoder levels` to check valid codec profiles and levels.

Use `ncly handbrake encode` to transcode a source into MP4, MKV, MOV, or WebM.
It supports custom presets, audio passthrough, picture sizing, video filters, subtitles, and hardware decoding options.

Use `ncly handbrake queue run` to execute a HandBrake JSON queue file.
