---
name: flac
description: Encode, decode, verify, or analyze local lossless FLAC audio files.
---

# flac

Use `ncly flac` for bounded local FLAC audio operations. Requires FLAC 1.5.0 or newer (`ncly doctor flac`) and no account or keys.

## Commands

- `ncly flac encode <input> <output> [--level 0..8] [--force] [--dry-run]`: encode one WAV, AIFF, or FLAC file to verified FLAC without changing `<input>`. Run `--dry-run` before writing
- `ncly flac decode <input> <output> [--force] [--dry-run]`: decode one FLAC file to WAV with STREAMINFO size and PCM MD5 verification
- `ncly flac test <input>`: verify FLAC stream integrity and embedded MD5 without writing files
- `ncly flac analyze <input> <output> [--force] [--dry-run]`: write a frame-level text analysis report for one FLAC file

## Safety

- Inputs stay intact; outputs never overwrite an existing file unless `--force` is passed (or confirmed interactively)
- Run `ncly describe flac encode --json` (or any subcommand) for exact flags and result schemas
