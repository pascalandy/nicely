# Map and web providers

Which map and web providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `chromium` | external | `chromium` | none | none | Render local HTML to PDF, a PNG screenshot, or the final DOM | Distilled; verified with `just distill verify` |
| `gdal` | external | `gdal` | none | none | Convert, reproject, clip, analyze, and inspect maps, elevation models, and vector data with GDAL | Distilled; verified with `just distill verify` |
| `gpsbabel` | external | `gpsbabel` | none | none | Convert, merge, filter, and inspect files of GPS data, and geotag photos | Distilled; verified with `just distill verify` |
| `singlefile` | external | `single-file`, `node`, `chromium`, `sleep` | none | none | Save or print local HTML, archive a list or follow local links | Distilled; verified with `just distill verify` |
