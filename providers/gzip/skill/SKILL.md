---
name: gzip
description: Compress, decompress, verify integrity of, or inspect local gzip (.gz) files.
---

# gzip

GNU `gzip` is open and requires no account, key, or payment.
Every command keeps the input file unchanged and refuses to overwrite an existing output without `--force` or interactive confirmation.

- Use `ncly gzip compress` to compress one local file to a `.gz` destination; test with `--dry-run` first
- Use `ncly gzip decompress` to extract one local `.gz` file to a destination; test with `--dry-run` first
- Use `ncly gzip test` to verify integrity of a `.gz` archive without writing files
- Use `ncly gzip list` to inspect compressed and uncompressed sizes of a `.gz` archive
