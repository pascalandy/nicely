---
name: ffmpeg
description: Convert, compress, remux, trim, join, filter, inspect, or verify video and audio files. Extract or strip audio and subtitles, make GIFs, export frames, edit metadata, manage attachments, generate test media, or list ffmpeg capabilities.
---

# ffmpeg

ffmpeg runs locally and needs no account, key, or payment.

Use `ncly ffmpeg list` to check installed formats, codecs, filters, pixel or sample formats, and channel layouts. It also lists bitstream filters, protocols, dispositions, colors, hardware accelerators, sources, and sinks.

Use `ncly ffmpeg inspect` to read container format, duration, streams, metadata, chapters, execution graphs, packet dumps, or timestamp debug counts.
Use `ncly ffmpeg verify` to decode every stream and catch corrupted frames or excessive decode errors.

Use `ncly ffmpeg convert` to transcode video or audio with explicit codecs, bitrates, targets, presets, or encoder tuning.
Use `ncly ffmpeg remux` to copy streams into a new container, map streams, apply bitstream filters, or drop stream types without re-encoding.
Use `ncly ffmpeg trim` to cut a segment from a start offset or from the end of a file.
Use `ncly ffmpeg concat` to join matching media files or loop one input.
Use `ncly ffmpeg mux` to combine streams from multiple files, pad audio, align timestamps, or define programs and stream groups.
Use `ncly ffmpeg filter` to run a complex filtergraph across one or more inputs.

Use `ncly ffmpeg audio extract` to save only the audio track from a video.
Use `ncly ffmpeg audio convert` to resample, re-encode, filter, or change channel layouts on audio.
Use `ncly ffmpeg audio strip` to remove audio tracks from a video.

Use `ncly ffmpeg video gif` to turn a video clip into a palette-optimized animated GIF.
Use `ncly ffmpeg video frames` to export video frames as numbered images.
Allow space for a private copy of the complete set. A concurrent edit stops publication of the set.
Use `ncly ffmpeg video from-images` to assemble numbered images into a video.
Use `ncly ffmpeg video scale` to resize, filter, crop, or change frame rate and aspect ratio.
Use `ncly ffmpeg video two-pass` for two-pass bitrate-targeted video encoding.

Use `ncly ffmpeg subtitle add` to mux an external subtitle file into a container.
Use `ncly ffmpeg subtitle extract` to save a subtitle track to its own file.
Use `ncly ffmpeg subtitle strip` to remove subtitle tracks without re-encoding.

Use `ncly ffmpeg metadata read` to extract container tags and chapters.
Use `ncly ffmpeg metadata set` to update tags, dispositions, recording timestamps, display orientation, HDR metadata, or timecode.

Use `ncly ffmpeg attachment add` to embed a file in a Matroska container. Use `ncly ffmpeg attachment extract` for one attachment or `ncly ffmpeg attachment extract-all` for every attachment.
Use `ncly ffmpeg generate` to synthesize test video or audio streams without external fixtures.
Use `ncly ffmpeg capture` to record a bounded clip from a local audio, video, or screen device.
Use `ncly ffmpeg sdp` to export an RTP session description file for a media stream.
