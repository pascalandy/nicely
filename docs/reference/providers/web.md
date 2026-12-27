# Map and web providers

Which map and web providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `buku` | external | `buku` | none | none | List tags, pick a random bookmark, swap indexes, reorder by title and import a Chromium Bookmarks file. Save, find, edit, import, and export local bookmarks. Clear all tags on one bookmark with `--clear-tags`. To change an address, give one index and a nonempty title | Distilled; verified with `just distill verify` |
| `chromium` | external | `chromium` | none | none | Render local HTML to PDF, a PNG screenshot, or the final DOM | Distilled; verified with `just distill verify` |
| `gdal` | external | `gdal` | none | none | Convert, reproject, clip, analyze, and inspect maps, elevation models, and vector data with GDAL | Distilled; verified with `just distill verify` |
| `gpsbabel` | external | `gpsbabel` | none | none | Convert, merge, filter, and inspect files of GPS data, and geotag photos | Distilled; verified with `just distill verify` |
| `monolith` | external | `monolith` | none | none | Save a local page (path or `file:///` URL) as one HTML file. Select assets, isolate the page, set a local base or expose noscript content. | Distilled; verified with `just distill verify` |
| `shotscraper` | external | `ffmpeg`, `shot-scraper` | none | none | Capture local HTML screenshots, PDF, HTML, accessibility, JavaScript results, request logs, HAR resources and WebM or MP4 video | Distilled; verified with `just distill verify` |
| `singlefile` | external | `single-file`, `node`, `chromium`, `sleep` | none | none | Save or print local HTML, archive a list or follow local links | Distilled; verified with `just distill verify` |
