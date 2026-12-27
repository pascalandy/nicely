---
name: docling
description: Convert local office documents, web pages, e-books and CSV tables to Markdown or structured documents, list model presets and inspect engine options.
---

# Docling

Docling 2.159.2 runs locally without an account or payment. Allow time for PyTorch to load on each call.

- Use `ncly docling convert` for one DOCX, PPTX, XLSX, HTML, EPUB or CSV file. Choose Markdown (md), json, yaml, html, text, doctags or latex. Start with a dry run and choose an unused destination. The dry run checks paths and the program. Conversion and publication remain pending
- Use `ncly docling models` to inspect preset metadata without downloading weights
- Use `ncly docling options` to discover engines for ocr, layout or table-structure. Supply an engine name to see its option table

Conversion uses placeholders by default. For simple HTML with sibling PNG files, choose `--html-image-fetch local --to json`. Only plain text markup and img tags with a single src attribute are supported. Use `--to chunks --chunks-type hierarchical` for HTML to JSON Lines. Convert text PDFs to Markdown with the native pipeline, without OCR. It never requests remote images or loads external plugins. Use trusted local documents.

- Try `ncly docling convert page.html page.json --to json --html-image-fetch local --dry-run` first. Use at least one image, with a simple ASCII name ending in lowercase `.png`. Avoid links, subdirectories, other attributes and rich markup
- Keep HTML under 4 MiB or equal, reconstructed markup within 32 MiB and each PNG within 8 MiB and 16 million pixels. The same image limits apply to the embedded result
- Use `ncly docling convert page.html page.jsonl --to chunks --chunks-type hierarchical`. Remote services are unavailable
- Use `ncly docling convert report.pdf report.md` for text PDFs starting with `%PDF-`. The dry run checks the signature. Text extraction remains pending

## Use a local model

Pass `--model-cache models/hub` to select an existing Hub cache. Otherwise Docling checks HF_HUB_CACHE, HF_HOME/hub or the default user cache under huggingface/hub. Each option requires a populated refs/main and its snapshot. Start with --dry-run to check file presence. Model loading and inference run only during conversion. No weights or tokenizers are downloaded.

- Classify sibling PNGs with `ncly docling convert page.html classes.json --to json --html-image-fetch local --enrich-picture-classes`. Use docling-project/DocumentFigureClassifier-v2.5. Read predictions in each picture's meta.classification
- Extract layout with `ncly docling convert report.pdf layout.md --pipeline standard`. Use docling-project/docling-layout-heron. OCR and table recognition stay off. The default pipeline is native
- Count tokens with `ncly docling convert page.html hybrid.jsonl --to chunks --chunks-type hybrid`. Use sentence-transformers/all-MiniLM-L6-v2 with sentence_bert_config.json and tokenizer files. No embedding weights are needed

## Read scans and tables

OCR can misread text even when conversion succeeds. Compare words, quantities and cell positions with the source. One test read “Opal” as “ledao” in row 4, column 1. The CLI prints this risk and returns `ocr_warning` in JSON when you select OCR.

Use Markdown output and `--pipeline standard --artifacts-path assets`. Keep these files in the local assets directory. The conversion checks the selected files before starting. Leave out `--model-cache` when using this directory.

- Put Heron config.json, preprocessor_config.json and model.safetensors under `docling-project--docling-layout-heron/`
- For tables, put tm_config.json and tableformer_accurate.safetensors under `docling-project--docling-models/model_artifacts/tableformer/accurate/`
- For OCR, put PP-OCRv6_det_small.onnx, PP-OCRv6_rec_small.onnx and ch_ppocr_mobile_v2.0_cls_mobile.onnx under `RapidOcr/`. Docling needs RapidOCR and ONNX Runtime in its own environment

Try each command with `--dry-run` first.

- Recover a text PDF grid with `ncly docling convert grid.pdf grid.md --pipeline standard --artifacts-path assets --tables`
- Read a scan with `ncly docling convert scan.pdf scan.md --pipeline standard --artifacts-path assets --ocr`. A local PNG within the image limits also works
- Combine both with `ncly docling convert scan.pdf grid.md --pipeline standard --artifacts-path assets --ocr --tables`
