---
name: use-nicely
description: Use when asked for Nicely, ncly, or a task that a Nicely provider can do. Examples include transcribing a YouTube video, converting video to MP4, downloading subtitles, shrinking an image, and running a Codex task. Other tasks include editing audio, merging PDFs, querying data, unpacking archives, finding files, checking disk space, and converting GPS tracks. Also use for drawings, barcodes, documents, calculations, security, calendars, time tracking, and system reports.
---

# Use Nicely

1. Run `ncly skill view nicely`.
   If `ncly` is missing, give the user the [install command for their system](https://github.com/pascalandy/nicely/blob/main/docs/how-to/installation.md#install) and stop.
2. Follow the installed skill for the rest of the task.
3. If you need a provider name, read only the matching page below.
4. Run `ncly describe --json` to find the installed commands, even if the catalog has no match.
   For example, a separate provider can supply `image shrink` or `video convert`.
5. If the command is missing, report which task is unavailable.
   Before you offer installation, consult `ncly skill view nicely-providers`.
   Wait for consent before you install anything.
6. For an installed command, run `ncly describe PATH --json` with its full path.
7. For an external provider, run `ncly skill view SLUG` with its provider name.
   The bundled `nicely` skill covers `ncly skill`.

## Find a provider by task

- [Codex, skills, and YouTube transcripts](references/general.md)
- [Audio and music](references/audio.md)
- [Video, subtitles, and media streams](references/video.md)
- [Images, photos, colors, and GIFs](references/images.md)
- [SVG, drawings, QR codes, and barcodes](references/drawings.md)
- [PDF and PostScript](references/pdf.md)
- [Documents, scans, spelling, books, and journals](references/documents.md)
- [Data, spreadsheets, databases, and calculations](references/data.md)
- [Archives and ISO images](references/archives.md)
- [Files, backups, and disk space](references/files.md)
- [Encryption, passwords, VPNs, and malware scans](references/security.md)
- [Tasks, calendars, and time tracking](references/tasks.md)
- [System information and resource usage](references/system.md)
- [Maps and GPS tracks](references/web.md)
