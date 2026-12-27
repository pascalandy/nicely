---
name: ffmpegnormalize
description: Match loudness, set peak or RMS levels, normalize an album, or write ReplayGain tags to an MP3 copy.
---

# Audio loudness

Use trusted local media. Choose `ebu` for −23 LUFS, `peak` for the loudest sample, or `rms` for average power. Peak and RMS take whole dB from −99 to 0 (default −23). Choose `preset` for podcast (default), broadcast, audiobook, music, night-mode or streaming-video. These commands export WAV audio, including from a video.

Use `plan` to ask the tool to rehearse EBU processing without producing a file or reporting a measurement. A write's `--dry-run` checks paths and prerequisites only.

Use `album` with a destination ZIP followed by at least two tracks. It shifts them together to a −3 dB peak and stores numbered WAV files in input order. Use `replaygain` for an MP3 player that reads volume tags. It copies the MP3 and checks that the audio packets stay the same.

Keep the output distinct from every input. Review an existing destination before authorizing replacement with `--force`.
