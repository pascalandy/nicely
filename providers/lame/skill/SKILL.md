---
name: lame
description: Encode local audio to MP3, decode MP3 to WAV, or list supported ID3 genres.
---

# LAME

LAME is a local, free command line tool. It needs no account or key. Version 4.0 or newer is required.

- Use `ncly lame encode` to create an MP3 from one local audio file
- Use `--quality` for variable bitrate quality, or `--bitrate` for constant bitrate
- Use `ncly lame decode` to write a WAV file from an MP3
- Use `ncly lame genre list` to list supported ID3 genres
- Encode and decode keep the input unchanged and require `--force` to replace an existing output; use `--dry-run` to check a conversion first
