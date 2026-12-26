# Map and web providers

Which map and web providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `buku` | external | `buku` | none | none | Save, find, change, import, and export the bookmarks of a local buku database | Distilled; verified with `just distill verify` |
| `gdal` | external | `gdal` | none | none | Convert, reproject, clip, analyze, and inspect maps, elevation models, and vector data with GDAL | Distilled; verified with `just distill verify` |
| `gpsbabel` | external | `gpsbabel` | none | none | Convert, merge, filter, and inspect files of GPS data, and geotag photos | Distilled; verified with `just distill verify` |
