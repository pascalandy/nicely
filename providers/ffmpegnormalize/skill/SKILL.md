---
name: ffmpegnormalize
description: Match loudness, set peak or RMS levels, normalize an album, or write ReplayGain tags to a media copy.
---

# Audio loudness

Use trusted local media. Choose `ebu` for −23 LUFS, `peak` for the loudest sample, or `rms` for average power. Peak and RMS take whole dB from −99 to 0 (default −23). Choose `preset` for podcast (default), broadcast, audiobook, music, night-mode or streaming-video. These commands export 32-bit PCM WAV audio, including from a video. They reject unmeasurable audio and results more than 0.5 dB or LU from the target.

Use `plan` to ask the tool to rehearse EBU processing without producing a file or reporting a measurement. A write's `--dry-run` checks paths and prerequisites only.

Use `album` with a destination ZIP followed by at least two tracks. It shifts them together to a −3 dB peak and stores numbered WAV files in input order. Use `replaygain` to tag a copy with the same extension (MP3, M4A, MP4, OGG Vorbis or Opus). It checks the tags and audio packets. Opus players use R128_TRACK_GAIN. The result gives gain_q8 in units of 1/256 dB. Album peak_span_db gives the difference between the highest and lowest output peaks in whole dB.

Keep the output distinct from every input. Review an existing destination before authorizing replacement with `--force`.
