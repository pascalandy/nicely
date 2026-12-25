# First-party providers

Which providers live in this repository, what do they require, and how do you inspect their commands?

This page is checked against every `providers/*/manifest.toml` in `just test-docs`.
Run `ncly describe <provider> --json` to list a provider's commands, and a leaf path such as `ncly describe qpdf check --json` for flags and schemas.
Run `ncly doctor <provider>` to check prerequisites, `ncly skill view <provider>` for an external provider skill, or `ncly skill view nicely` for bundled skills.

## First-party providers

`skill` compiles into `ncly`.
`just install` builds all forty-three external providers into `~/.local/share/nicely/extensions/` (or `$XDG_DATA_HOME/nicely/extensions/`).

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `agent` | external | `codex` | none | none | Run trusted tasks through Codex | Established ([spec](../../providers/agent/spec.md)) |
| `autoeditor` | external | `auto-editor` | `yt-dlp` | `autoeditor` (optional) | Cut silence or motion, export timelines, inspect media, and transcribe with Whisper | Distilled; live proof in [W27B](../../plan/waves/W27B-provider-distillation.md) |
| `avifenc` | external | `avifenc`, `avifdec` | none | none | Encode local JPEG, PNG, and Y4M images to AVIF as a still, grid, progressive, or layered image | Distilled; verified with `just distill verify` |
| `cjxl` | external | `cjxl`, `djxl` | none | none | Encode local images to JPEG XL, transcode a JPEG losslessly, and benchmark an encode | Distilled; verified with `just distill verify` |
| `ddrescue` | external | `ddrescue` | none | none | Rescue data from damaged regular files, and map, resume, or fill the copy | Distilled; verified with `just distill verify` |
| `duckdb` | external | `duckdb` | none | none | Query data files and DuckDB databases, and change, load, dump, and export them | Distilled; verified with `just distill verify` |
| `duf` | external | `duf` | none | none | Show the space and inodes of mounted filesystems, and list mounts with their options | Distilled; verified with `just distill verify` |
| `dust` | external | `dust` | none | none | Find what takes disk space, the largest files and folders, file types, file counts, and newest times | Distilled; verified with `just distill verify` |
| `editly` | external | `editly`, `ffmpeg`, `ffprobe` | `xvfb-run` | none | Compose and render videos or animated GIFs with editly | Distilled; live proof in [W27B](../../plan/waves/W27B-provider-distillation.md) |
| `fd` | external | `fd` | none | none | Find local files and folders, list their details, and print their paths through a template | Distilled; verified with `just distill verify` |
| `ffmpeg` | external | `ffmpeg` | none | none | Convert, inspect, trim, filter, and package media with ffmpeg | Distilled; live proof in [W27B](../../plan/waves/W27B-provider-distillation.md) |
| `flac` | external | `flac` | none | none | Encode, decode, verify, and analyze local FLAC audio files | Distilled; verified with `just distill verify` |
| `ghostscript` | external | `gs` | none | none | Render pages, rewrite PDF or PostScript files, extract text, and validate documents with Ghostscript | Distilled; verified with `just distill verify` |
| `graphicsmagick` | external | `gm` | none | none | Convert, change, compare, and combine images with GraphicsMagick | Distilled; verified with `just distill verify` |
| `gzip` | external | `gzip` | none | none | Compress, decompress, verify, and inspect local gzip archives | Distilled; verified with `just distill verify` |
| `handbrake` | external | `HandBrakeCLI` | none | none | Scan, transcode, and manage presets for video files with HandBrakeCLI | Distilled; live proof in [W27B](../../plan/waves/W27B-provider-distillation.md) |
| `hunspell` | external | `hunspell` | none | none | Check, correct, and analyze the spelling of local text files, and list dictionaries | Distilled; verified with `just distill verify` |
| `imagemagick` | external | `magick` | none | none | Convert, change, compare, and combine images with ImageMagick | Distilled; verified with `just distill verify` |
| `jq` | external | `jq` | none | none | Query, transform, build, and check local JSON files with jq filters | Distilled; verified with `just distill verify` |
| `lame` | external | `lame` | none | none | Encode and decode local audio and list ID3 genres | Distilled; verified with `just distill verify` |
| `libheif` | external | `heif-dec` | none | none | Convert HEIC, HEIF, and AVIF images, and take out their frames, tiles, depth maps, and metadata | Distilled; verified with `just distill verify` |
| `librsvg` | external | `rsvg-convert` | none | none | Convert SVG drawings to PNG, PDF, PostScript, EPS, or plain SVG | Distilled; verified with `just distill verify` |
| `mediainfo` | external | `mediainfo` | none | none | Read the technical details and tags of local media files with MediaInfo | Distilled; verified with `just distill verify` |
| `mkvtoolnix` | external | `mkvmerge` | none | none | Build, split, join, and describe Matroska (MKV) and WebM files without encoding them again | Distilled; verified with `just distill verify` |
| `mpv` | external | `mpv` | none | none | Inspect, play, encode, and extract media with mpv | Distilled; live proof in [W27B](../../plan/waves/W27B-provider-distillation.md) |
| `ncdu` | external | `ncdu` | none | none | Save the disk usage of a folder as a JSON export, and check, sum up, or compress such an export | Distilled; verified with `just distill verify` |
| `oathtool` | external | `oathtool` | none | none | Generate and check HOTP and TOTP one-time passwords from a key file | Distilled; verified with `just distill verify` |
| `ouch` | external | `ouch` | none | none | Pack, unpack, and list local archives of many formats | Distilled; verified with `just distill verify` |
| `poppler` | external | `pdftotext` | none | none | Extract the text of PDF files, with its layout or the position of each word | Distilled; verified with `just distill verify` |
| `potrace` | external | `potrace` | none | none | Trace black and white bitmaps into vector files, multipage documents, or smooth gray images | Distilled; verified with `just distill verify` |
| `qalculate` | external | `qalc` | none | none | Calculate, convert units and number bases, solve equations, and look up functions, units, and constants | Distilled; verified with `just distill verify` |
| `qpdf` | external | `qpdf` | none | none | Inspect and transform PDF files | Distilled; live proof in [W27B](../../plan/waves/W27B-provider-distillation.md) |
| `qrencode` | external | `qrencode` | none | none | Make QR Codes and Micro QR Codes as image files or terminal text, and split data over several codes | Distilled; verified with `just distill verify` |
| `sevenzip` | external | `7z` | none | none | Read, create, change, and check archives with 7-Zip, such as 7z, zip, rar, tar, and iso | Distilled; verified with `just distill verify` |
| `sqlite` | external | `sqlite3` | none | none | Query, change, export, import, copy, repair, and inspect SQLite databases and archives | Distilled; verified with `just distill verify` |
| `skill` | bundled | none | none | none | Find, view, and check the skills that teach agents | Established ([spec](../../providers/skill/spec.md)) |
| `subliminal` | external | `subliminal` | `ffprobe`, `mkvmerge` | none | Download subtitles for videos and manage the subliminal cache | Distilled; live proof in [W27B](../../plan/waves/W27B-provider-distillation.md) |
| `tar` | external | `tar` | none | none | Create, list, extract, change, and compare local tar archives | Distilled; verified with `just distill verify` |
| `tesseract` | external | `tesseract` | none | none | Read text from local images, write hOCR, TSV, ALTO, or PDF output, and list OCR languages | Distilled; verified with `just distill verify` |
| `transcript` | external | `uv`, `python3` | none | `deepgram` | Transcribe YouTube videos with Deepgram | Established ([spec](../../providers/transcript/spec.md)) |
| `xz` | external | `xz` | none | none | Compress, decompress, verify, and inspect local XZ archives | Distilled; verified with `just distill verify` |
| `yq` | external | `yq` | none | none | Query, change, convert, and check YAML, TOML, XML, CSV, INI, and other local data files | Distilled; verified with `just distill verify` |
| `zbar` | external | `zbarimg` | none | none | Read QR codes and barcodes from local images, and extract the raw payload of a code | Distilled; verified with `just distill verify` |
| `zstd` | external | `zstd` | none | none | Compress, decompress, verify, inspect, train dictionaries, and benchmark local Zstandard data | Distilled; verified with `just distill verify` |

## Inspect live commands

Do not rely on static command lists. Query the installed provider directly:

```bash
ncly <provider> --help
ncly describe <provider> --json
ncly describe qpdf check --json
ncly doctor <provider> --json
ncly skill view qpdf     # external providers; use `ncly skill view nicely` for bundled skills
```

Check offline distillation records for the forty-one distilled providers with `just distill verify --offline --all`.
Browse candidate tools and verified install chains in the [tool graph](../tool-graph/README.md).

## Standalone providers outside Nicely

External providers can also live in their own repositories created from this repository's Copier template.
Examples include `ncly-video-convert` and `ncly-image-shrink`.
Named providers share a domain root such as `video convert` while keeping independent slugs for config, doctor checks, and grants.
See [How Nicely works](../explanation/how-nicely-works.md#provider-template-and-verification) and `ncly skill view nicely-providers` to install or build them.
