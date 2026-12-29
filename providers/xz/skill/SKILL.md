---
name: xz
description: Compress, decompress, verify, or inspect local XZ archives.
---

# xz

Use `ncly xz` for bounded local XZ archive operations. Requires XZ Utils 5.8.4 or newer (`ncly doctor xz`) and no account or keys.

## Commands

- `ncly xz compress <input> <output> [--level 0..9] [--extreme] [--force] [--dry-run]`: compress one regular file without changing `<input>`. Run `--dry-run` before writing
- `ncly xz decompress <input> <output> [--force] [--dry-run]`: decompress one `.xz` archive without changing `<input>`. Zero-byte outputs return `XZ_EMPTY_OUTPUT`
- `ncly xz test <input>`: verify archive integrity without writing files
- `ncly xz list <input>`: report streams, blocks, exact compressed/uncompressed bytes, and integrity check type

## Safety

- Inputs stay intact; outputs never overwrite an existing file unless `--force` is passed (or confirmed interactively)
- Run `ncly describe xz compress --json` (or any subcommand) for exact flags and result schemas
