---
name: ffmpegnormalize
description: Match loudness, set peak or RMS levels, apply a loudness preset, normalize an album, or write ReplayGain tags to a media copy.
---

# Audio loudness

Use trusted local media and keep the destination distinct from every input.

- Use `ebu` to normalize a track to −23 LUFS using EBU R128.
- Use `peak` to target the loudest sample level, or `rms` to target average power.
- Use `preset` to apply a built-in loudness profile.
- Use `plan` to rehearse EBU processing without writing a file. The first pass measures loudness, but the command does not return the measurement.
- Use `album` to normalize multiple tracks together to a −3 dB peak inside a ZIP of numbered WAV files.
- Use `replaygain` to write verified ReplayGain tags to a matching-extension copy (MP3, M4A, MP4, OGG Vorbis, or Opus) without altering audio packets. For multiple audio streams, the first stream determines the shared gain.

The WAV writers export 32-bit PCM audio, including from video inputs, and reject unmeasurable audio or off-target output.
A writer's `--dry-run` checks paths, WAV chunk boundaries, and prerequisites; media decoding and verification run during execution.
Review an existing destination before authorizing replacement with `--force`.
Run `ncly describe ffmpegnormalize <command> --json` for exact flags, value ranges, preset names, and result schemas.
