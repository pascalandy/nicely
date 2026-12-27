# Archive providers

Which archive providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `atool` | external | `atool` | `tar`, `gzip`, `bzip2`, `xz`, `lzma`, `lzop`, `7z`, `zip`, `unzip`, `unrar`, `cpio`, `cat`, `find`, `ar`, `diff` | none | Make, unpack, read, compare, and convert archives of many formats | Distilled; verified with `just distill verify` |
| `gzip` | external | `gzip` | none | none | Compress, decompress, verify, and inspect local gzip archives | Distilled; verified with `just distill verify` |
| `ouch` | external | `ouch` | none | none | Pack, unpack, and list local archives of many formats | Distilled; verified with `just distill verify` |
| `sevenzip` | external | `7z` | none | none | Read, create, change, and check archives with 7-Zip, such as 7z, zip, rar, tar, and iso | Distilled; verified with `just distill verify` |
| `tar` | external | `tar` | none | none | Create, list, extract, change, and compare local tar archives | Distilled; verified with `just distill verify` |
| `unar` | external | `unar` | none | none | Extract archives, read member bytes and list filename encodings | Distilled; verified with `just distill verify` |
| `unrar` | external | `unrar` | none | none | List, test, and extract local RAR archives, with volumes, passwords, and damaged files | Distilled; verified with `just distill verify` |
| `xorriso` | external | `xorriso` | none | none | Create, read, change, check, and extract ISO image files | Distilled; verified with `just distill verify` |
| `xz` | external | `xz` | none | none | Compress, decompress, verify, and inspect local XZ archives | Distilled; verified with `just distill verify` |
| `zip` | external | `zip`, `unzip` | none | none | Create, change, list, test and extract unencrypted ZIP archives | Distilled; verified with `just distill verify` |
| `zstd` | external | `zstd` | none | none | Compress, decompress, verify, inspect, train dictionaries, and benchmark local Zstandard data | Distilled; verified with `just distill verify` |
