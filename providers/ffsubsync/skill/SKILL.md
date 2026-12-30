---
name: ffsubsync
description: Align local subtitles and diagnose synchronization problems.
---

# ffsubsync

Use UTF-8 SRT subtitles. Preview writes before replacing a file. For automatic matching, place `movie.srt` beside `movie.mkv`. For a language suffix such as `movie.fr.srt`, use explicit sync.

- Use `ncly ffsubsync sync` to align subtitles to a reference
- Use `ncly ffsubsync auto-detect` to align the matching sibling SRT file to local media
- Use `ncly ffsubsync overwrite` to align and replace a subtitle file
- Use `ncly ffsubsync merge` to combine aligned cues with reference subtitles
- Use `ncly ffsubsync offset` to shift all cue times by a fixed delay
- Use `ncly ffsubsync extract` to extract the first embedded subtitle track
- Use `ncly ffsubsync serialize` to cache reference speech activity in NPZ format
- Use `ncly ffsubsync test-case` to package input and aligned subtitles with the reference SRT or speech cache for diagnosis. The archive omits the machine-specific log
