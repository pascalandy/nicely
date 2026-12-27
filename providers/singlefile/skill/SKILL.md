---
name: singlefile
description: Save or print a local HTML page rendered by Chromium.
---

Use trusted local .html or .htm files only. Chromium executes page scripts and can read local assets. Remote resources may be missing. For strict isolation, run offline.

- Preview a write with `ncly singlefile save page.html copy.html --dry-run`. This checks paths and programs without loading the page
- Run `ncly singlefile save page.html copy.html` to embed assets in one file. Use `--force` only after approving replacement
- Run `ncly singlefile dump page.html` for HTML on stdout or add `--json` for the html and bytes fields

With Node.js installed, use `pnpm add -g single-file-cli` after approval. The tool graph also lists `npm install -g single-file-cli`.
On macOS, put Homebrew's GNU sleep first on PATH with `export PATH="$(brew --prefix coreutils)/libexec/gnubin:$PATH"`.
Run `ncly doctor singlefile --json` to check all four programs.
