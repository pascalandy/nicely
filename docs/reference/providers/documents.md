# Document and language providers

Which document and language providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `hunspell` | external | `hunspell` | none | none | Check, correct, and analyze the spelling of local text files, and list dictionaries | Distilled; verified with `just distill verify` |
| `tesseract` | external | `tesseract` | none | none | Read text from local images, write hOCR, TSV, ALTO, or PDF output, and list OCR languages | Distilled; verified with `just distill verify` |
