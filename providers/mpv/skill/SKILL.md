---
name: mpv
description: Inspect media files and live mpv sockets, play audio or video, transcode and trim media, extract video frames or PCM audio, dump or record streams, write playback timing stats, and list mpv codecs, formats, filters, outputs, profiles, protocols, and properties.
---

# mpv

mpv runs locally and needs no account, key, or payment.

Use `ncly mpv inspect` to read media duration, resolution, codecs, tracks, chapters, and metadata as JSON.
Pass a socket to inspect a running mpv instance over JSON IPC.

Use `ncly mpv play` to play local media, URLs, rawvideo streams, or playlists.
Add headless mode to decode and validate playback without opening a window or audio device.

Use `ncly mpv encode` to transcode media, trim ranges, apply filters, burn subtitles, or edit metadata tags.
Use `ncly mpv frame extract` to export video frames as PNG, JPEG, WebP, JXL, or AVIF images.
Use `ncly mpv audio extract` to decode audio tracks into WAVE or raw PCM files.

Use `ncly mpv stream dump` to copy raw bytes from a file, slice, archive, or URL.
Use `ncly mpv stream record` to save demuxed packets into a matching container during playback.
Use `ncly mpv stats` to record playback timing events to a file.

Use `ncly mpv list` to discover available codecs, formats, filters, outputs, profiles, scalers, protocols, commands, keys, or properties.
