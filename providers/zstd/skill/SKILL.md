---
name: zstd
description: Compress, decompress, verify, inspect, train dictionaries, or benchmark local Zstandard files.
---

# zstd

Use `ncly zstd` for bounded local Zstandard operations. Requires Zstandard CLI 1.6.0 or newer (`ncly doctor zstd`) and no account or keys.

## Commands

- `ncly zstd compress <input> <output> [--level 1..19] [--force] [--dry-run]`: compress one regular file without changing `<input>`. Run `--dry-run` before writing
- `ncly zstd decompress <input> <output> [--force] [--dry-run]`: decompress one `.zst` archive without changing `<input>`. Zero-byte outputs return `ZSTD_EMPTY_OUTPUT`
- `ncly zstd test <input>`: verify archive integrity without writing files
- `ncly zstd list <input>`: report frame count and exact compressed/uncompressed bytes (`uncompressed_size_known` is `false` for streamed frames without content size)
- `ncly zstd train <output> <samples...> [--maxdict <bytes>] [--force] [--dry-run]`: build a dictionary from multiple sample files (zstd requires enough distinct samples). Run `--dry-run` before writing
- `ncly zstd benchmark <input> [--level 1..19]`: run a bounded 1-second quiet compression benchmark

## Safety

- Inputs stay intact; outputs never overwrite an existing file unless `--force` is passed (or confirmed interactively)
- Run `ncly describe zstd compress --json` (or any subcommand) for exact flags and result schemas
