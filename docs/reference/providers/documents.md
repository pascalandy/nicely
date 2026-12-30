# Document and language providers

Which document and language providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `calibre` | external | `ebook-convert`, `uv` | none | none | Convert local EPUB books to PDF or PDF to EPUB, list built-in recipes, and convert local RSS feeds with embedded articles to EPUB | Distilled |
| `docling` | external | `docling` | none | none | Convert local office files, HTML, EPUB, CSV and text PDFs. Embed sibling PNGs or split HTML into hierarchical chunks. List model presets and inspect engine options | Distilled; verified with `just distill verify` |
| `espeakng` | external | `espeak-ng` | none | none | List voices, render and split WAV speech, save phonemes, inspect IPA and traces, and compile English dictionaries, debug rules, tunes and phoneme tables | Distilled; verified with `just distill verify` |
| `hunspell` | external | `hunspell` | none | none | Check, correct, and analyze the spelling of local text files, and list dictionaries | Distilled; verified with `just distill verify` |
| `jrnl` | external | `jrnl` | none | none | Write, search, count, export, and import the entries of plain-text jrnl journals | Distilled; verified with `just distill verify` |
| `kepubify` | external | `kepubify` | none | none | Convert an EPUB book to a Kobo EPUB book, with typographic punctuation, extra CSS, hyphenation, or replaced text | Distilled; verified with `just distill verify` |
| `languagetool` | external | `languagetool`, `java` | none | none | Check grammar, analyze words and preview corrections in local text | All 11 commands passed live assertions with LanguageTool 6.8. |
| `libreoffice` | external | `soffice`, `basename`, `dirname`, `ls`, `uname`, `grep`, `sed` | none | none | Convert local office files and read text or embedded scripts | Distilled; verified with `just distill verify` |
| `markitdown` | external | `markitdown` | none | none | Convert local office files, PDFs, web pages, e-books, and data files to Markdown | Distilled; verified with `just distill verify` |
| `marpcli` | external | `marp`, `chromium` | none | none | Convert Markdown slide decks to HTML, PDF, PowerPoint, images, or presenter notes | Distilled; verified with `just distill verify` |
| `pandoc` | external | `pandoc`, `typst` | none | none | Convert documents. Only PDF needs Typst. Save reference files, extract media inline or to ZIP, evaluate Lua arithmetic, and inspect formats and templates | Distilled; verified with `just distill verify` |
| `scanimage` | external | `scanimage` | none | none | Scan pages from a scanner of this machine into image files, and list scanners and their options | Distilled; verified with `just distill verify` |
| `sdcv` | external | `sdcv` | none | none | List local StarDict dictionaries, look up words and search definitions | Distilled; verified with `just distill verify` |
| `tesseract` | external | `tesseract` | none | none | Read text from local images, write hOCR, TSV, ALTO, or PDF output, and list OCR languages | Distilled; verified with `just distill verify` |
| `trafilatura` | external | `trafilatura` | none | none | Extract articles and metadata from local HTML with Trafilatura. Filter by language with py3langid | Distilled; verified with `just distill verify` |
| `zk` | external | `zk` | none | none | Create, search, and index local Markdown notebooks | Distilled; verified with `just distill verify` |
