# First-party providers

Which providers live in this repository, what do they require, and how do you inspect their commands?

This page is checked against every `providers/*/manifest.toml` in `just test-docs`.
Run `ncly describe <provider> --json`, `ncly doctor <provider>`, or `ncly skill view <provider>` for live flags and schemas.

## First-party providers

`skill` compiles into `ncly`.
`just install` builds all nine external providers into `~/.local/share/nicely/extensions/` (or `$XDG_DATA_HOME/nicely/extensions/`).

| Provider | Kind | Required programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|
| `agent` | external | `codex` | none | Run trusted tasks through Codex | Established ([spec](../providers/agent/spec.md)) |
| `autoeditor` | external | `auto-editor`, `yt-dlp` | `autoeditor` | Cut silence or motion, export timelines, inspect media, and transcribe with Whisper | Distilled; live proof in [W27B](../plan/waves/W27B-provider-distillation.md) |
| `editly` | external | `editly`, `ffmpeg`, `ffprobe`, `xvfb-run` | none | Compose and render videos or animated GIFs with editly | Distilled; live proof in [W27B](../plan/waves/W27B-provider-distillation.md) |
| `ffmpeg` | external | `ffmpeg` | none | Convert, inspect, trim, filter, and package media with ffmpeg | Distilled; live proof in [W27B](../plan/waves/W27B-provider-distillation.md) |
| `handbrake` | external | `HandBrakeCLI` | none | Scan, transcode, and manage presets for video files with HandBrakeCLI | Distilled; live proof in [W27B](../plan/waves/W27B-provider-distillation.md) |
| `mpv` | external | `mpv` | none | Inspect, play, encode, and extract media with mpv | Distilled; live proof in [W27B](../plan/waves/W27B-provider-distillation.md) |
| `qpdf` | external | `qpdf` | none | Inspect and transform PDF files | Distilled; live proof in [W27B](../plan/waves/W27B-provider-distillation.md) |
| `skill` | bundled | none | none | Find, view, and check the skills that teach agents | Established ([spec](../providers/skill/spec.md)) |
| `subliminal` | external | `subliminal`, `ffprobe`, `mkvmerge` | none | Download subtitles for videos and manage the subliminal cache | Distilled; live proof in [W27B](../plan/waves/W27B-provider-distillation.md) |
| `transcript` | external | `uv`, `python3` | `deepgram` | Transcribe YouTube videos with Deepgram | Established ([spec](../providers/transcript/spec.md)) |

## Inspect live commands

Do not rely on static command lists. Query the installed provider directly:

```bash
ncly <provider> --help
ncly describe <provider> --json
ncly doctor <provider> --json
ncly skill view <provider>
```

Check offline distillation records for the seven distilled providers with `just distill check --all`.
Browse candidate tools and verified install chains in the [tool graph](tool-graph/README.md).

## Standalone providers outside Nicely

External providers can also live in their own repositories created from this repository's Copier template.
Examples include `ncly-video-convert` and `ncly-image-shrink`.
Named providers share a domain root such as `video convert` while keeping independent slugs for config, doctor checks, and grants.
See [How Nicely works](how-nicely-works.md#provider-template-and-verification) and `ncly skill view nicely-providers` to install or build them.
