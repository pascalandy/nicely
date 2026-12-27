# Drawing and barcode providers

Which drawing and barcode providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `gnuplot` | external | `gnuplot` | none | none | Plot functions, tables and surfaces, fit models, summarize data, load and save scripts, and render files | Distilled; verified with `just distill verify` |
| `inkscape` | external | `inkscape` | none | none | Export and measure SVG drawings and import PDF pages | Distilled; verified with `just distill verify` |
| `librsvg` | external | `rsvg-convert` | none | none | Convert SVG drawings to PNG, PDF, PostScript, EPS, or plain SVG | Distilled; verified with `just distill verify` |
| `potrace` | external | `potrace` | none | none | Trace black and white bitmaps into vector files, multipage documents, or smooth gray images | Distilled; verified with `just distill verify` |
| `qrencode` | external | `qrencode` | none | none | Make QR Codes and Micro QR Codes as image files or terminal text, and split data over several codes | Distilled; verified with `just distill verify` |
| `resvg` | external | `resvg` | none | none | Render SVG pages and objects as PNG, measure bounds and rendering time, and list fonts | Distilled; verified with `just distill verify` |
| `svgo` | external | `svgo`, `node` | none | none | Optimize SVG files and folders, encode data URIs, and list plugins | Distilled; verified with `just distill verify` |
| `zbar` | external | `zbarimg` | none | none | Read QR codes and barcodes from local images, and extract the raw payload of a code | Distilled; verified with `just distill verify` |
