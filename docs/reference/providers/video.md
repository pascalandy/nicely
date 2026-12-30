# Video providers

Which video providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` (optional) | Cut silence or motion, export timelines, inspect media, and transcribe with Whisper | Distilled; live proof in [W27B](../../../plan/waves/W27B-provider-distillation.md) |
| `editly` | external | `editly`, `ffmpeg`, `ffprobe` | `xvfb-run` | none | Compose and render videos or animated GIFs with editly | Distilled; live proof in [W27B](../../../plan/waves/W27B-provider-distillation.md) |
| `ffmpeg` | external | `ffmpeg` | none | none | Convert, inspect, trim, filter, and package media with ffmpeg | Distilled; live proof in [W27B](../../../plan/waves/W27B-provider-distillation.md) |
| `ffsubsync` | external | `ffsubsync`, `ffmpeg` | none | none | Align, shift, merge and extract subtitles, cache speech and create diagnostic archives | See [live plan](../../../providers/ffsubsync/live.json) |
| `handbrake` | external | `HandBrakeCLI` | none | none | Scan, transcode, and manage presets for video files with HandBrakeCLI | Distilled; live proof in [W27B](../../../plan/waves/W27B-provider-distillation.md) |
| `mediainfo` | external | `mediainfo` | none | none | Read the technical details and tags of local media files with MediaInfo | Distilled; verified with `just distill verify` |
| `mkvtoolnix` | external | `mkvmerge` | none | none | Build, split, join, and describe Matroska (MKV) and WebM files without encoding them again | Distilled; verified with `just distill verify` |
| `mpv` | external | `mpv` | none | none | Inspect, play, encode, and extract media with mpv | Distilled; live proof in [W27B](../../../plan/waves/W27B-provider-distillation.md) |
| `subliminal` | external | `subliminal` | `ffprobe`, `mkvmerge` | none | Download subtitles for videos and manage the subliminal cache | Distilled; live proof in [W27B](../../../plan/waves/W27B-provider-distillation.md) |
