---
name: use-nicely
description: Use when asked for Nicely, ncly, or a task that a Nicely provider can do. Examples include transcribing a YouTube video, converting video to MP4, downloading subtitles, shrinking an image, and running a Codex task. Other tasks include editing audio, merging PDFs, querying data, unpacking archives, finding files, checking disk space, and converting GPS tracks. Also use for drawings, barcodes, documents, calculations, security, calendars, time tracking, and system reports.
---

# Use Nicely

1. Run `ncly skill view nicely`.
   If `ncly` is missing, give the user the [install command for their system](https://github.com/pascalandy/nicely/blob/main/docs/how-to/installation.md#install) and stop.
2. Follow the installed skill throughout the task. For top-level discovery, run `ncly describe --depth 1 --json`.
3. If you need a provider name, read only the matching page below.
   If the page is missing, recommend a fresh copy of the entire `use-nicely` folder.
   Continue with command discovery even if the catalog has no match.
4. If you know the provider, list its commands with `ncly describe PROVIDER --json`, for example `ncly describe qpdf --json`.
   - If the command appears, continue at step 6.
   - If the list omits the command or `errors[].code` is `NOT_FOUND`, check the full list below.
   - For any other error, follow the installed skill's error instructions and stop discovery.

   If the provider is unknown or no command matches, search all installed commands.
   Separate providers can supply commands such as `image shrink` or `video convert`.
   With `jq`, use `ncly describe --json | jq -r '.commands[].path'` to read only the paths.
   Without `jq`, read the paths from `ncly describe --json`.
   If discovery fails, handle the error before you decide that a command is missing.
5. If the command is missing, report which task is unavailable.
   Before you offer installation, consult `ncly skill view nicely-providers`.
   Wait for consent before you install anything.
   After installation, repeat step 4. Otherwise, stop.
6. For an installed command, run `ncly describe PATH --json` with its full path.
7. For an external provider, run `ncly skill view SLUG` with its provider name.
   The bundled `nicely` skill covers `ncly skill`.

## Find a provider by task

- [Codex, skills, and YouTube transcripts](references/general.md)
- [Audio, music, and speech](references/audio.md)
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
- [Local mail, drafts, and attachments](references/mail.md)
- [System information and resource usage](references/system.md)
- [Maps, GPS tracks, and web map tiles](references/web.md)
- [Bun, Go, and Python projects, builds, and packages](references/packages.md)
