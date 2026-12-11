---
name: autoeditor
description: Cut silent or still sections from video and audio, preview cuts, and export NLE or JSON timelines. Inspect media metadata and codecs, extract detection levels, dump subtitles, manage cache, and transcribe with local Whisper models.
---

# autoeditor

`auto-editor` runs locally and needs no account, key, or payment for standard editing.
An optional granted `autoeditor` key unlocks high-resolution render limits.

Use `ncly autoeditor preview` to measure cut length, clip counts, and cut counts before rendering.

Use `ncly autoeditor edit` to remove silence or stillness and render edited video or audio files.
It also renders previously exported `.v3` JSON timeline files back into media.

Use `ncly autoeditor export` to write an NLE project file or a JSON timeline without re-encoding media.

Use `ncly autoeditor clip-sequence` to write each kept segment as a separate numbered media file.

Use `ncly autoeditor edit-url` to download an HTTP or HTTPS media URL through `yt-dlp` and render edits.

Use `ncly autoeditor info media` to inspect streams, frame rates, resolutions, and container metadata.
Use `ncly autoeditor info encoders`, `ncly autoeditor info decoders`, and `ncly autoeditor info codecs` to check container support.

Use `ncly autoeditor desc` to read description metadata from media files.

Use `ncly autoeditor levels` to extract per-frame loudness, motion, or subtitle activity values.

Use `ncly autoeditor subdump` to extract embedded text subtitles as structured cues.

Use `ncly autoeditor cache list` to inspect cached analysis entries and `ncly autoeditor cache clear` to delete them.

Use `ncly autoeditor whisper transcribe` to transcribe media to stdout with a local ggml model.
Use `ncly autoeditor whisper write` to save that transcription to a file.
