---
name: subliminal
description: Download subtitles for movies or TV episodes and clear the local subliminal subtitle cache.
---

# subliminal

Subliminal is open and works without an account, key, or payment.
Open providers such as `gestdown`, `addic7ed`, `opensubtitles`, `subtitulamos`, and `subtis` answer anonymously.
Optional accounts or refiner API keys belong in a private TOML file passed with `--config`, never on the command line.

Use `ncly subliminal download` to find and save matching subtitles for video files, directories, or video names.
Run it with `--dry-run` first to validate paths, options, and overwrite conflicts before calling providers.
Pass `--force` when overwriting existing external subtitles in non-interactive mode.

Use `ncly subliminal cache clear` to remove local `subliminal.dbm` cache files when cached lookups go stale or corrupt.
Pass `--force` in non-interactive mode when cache files exist.
