---
name: ffsubsync
description: Align local subtitles and diagnose synchronization problems.
---

# ffsubsync

Use UTF-8 SRT subtitles. Preview writes before replacing a file. For automatic matching, place `movie.srt` beside `movie.mkv`. A single suffixed sibling such as `movie.fr.srt` also works. Use explicit sync if several files match.

Use numbered cues with nonempty captions. FFsubsync collapses blank lines inside captions. Empty captions are refused because ffsubsync drops them.
Use offsets of at least one millisecond in either direction. Choose a shift that keeps every start at or above zero. Alignment preserves durations without frame rate conversion.
Merged pairs use reference timing. Merge refuses results that drop unpaired cues. Use sync to keep separate tracks.
Media checks run during execution. Except for extract, FFmpeg must decode every audio track even when embedded subtitles are usable. If the audio codec is unsupported, run `ncly ffsubsync extract movie.mkv reference.srt`, then `ncly ffsubsync sync reference.srt late.srt aligned.srt`.

A clean cut can go undetected without a reliable duration or decoder error. Allow space for a temporary copy of the reference.

- Use `ncly ffsubsync sync` to align subtitles to a reference
- Use `ncly ffsubsync auto-detect` to align the matching sibling SRT file to local media
- Use `ncly ffsubsync overwrite` to align and replace a subtitle file
- Use `ncly ffsubsync merge` to combine aligned cues with reference subtitles
- Use `ncly ffsubsync offset` to shift all cue times by a fixed delay
- Use `ncly ffsubsync extract` to extract the first embedded subtitle track
- Use `ncly ffsubsync serialize` to cache reference speech activity in NPZ format
- Use `ncly ffsubsync test-case` to package input and aligned subtitles with the reference SRT or speech cache for diagnosis. The archive omits the machine-specific log
