---
name: singlefile
description: Save or print local HTML, archive a list or follow local links.
---

Use trusted local .html or .htm files only. Chromium executes page scripts and can read local assets. Remote resources may be missing. For strict isolation, run offline.

- Preview a write with `ncly singlefile save page.html copy.html --dry-run`. This checks paths and programs without loading the page
- Run `ncly singlefile save page.html copy.html` to embed assets in one file. Use `--force` only after approving replacement
- Run `ncly singlefile dump page.html` for HTML on stdout or add `--json` for the html and bytes fields

With Node.js installed, use `pnpm add -g single-file-cli` after approval. The tool graph also lists `npm install -g single-file-cli`.
On macOS, put Homebrew's GNU sleep first on PATH with `export PATH="$(brew --prefix coreutils)/libexec/gnubin:$PATH"`.
Run `ncly doctor singlefile --json` to check all four programs.

## Archive several pages

- Run `ncly singlefile batch list.txt pages.zip` for up to 12 distinct pages in list order. Use UTF-8 text up to 64 KiB with one path or absolute hostless file:/// URL per line. Relative paths start in the working directory. Blank lines are ignored. List options and network URLs are unsupported
- Run `ncly singlefile crawl index.html pages.zip` for a static reading copy. Start with a path or file:/// URL. Follow HTML anchors up to two hops under the starting directory, in breadth-first order. External links are skipped. Scripts, styles, embedded resources and original attributes are stripped. Use save for a rendered page with assets
- Crawl accepts up to 12 UTF-8 pages of 2 MiB each. Broken in-scope links, escaping symlinks or excess pages fail the capture. Both commands require all expected HTML files, at most 32 MiB combined, within a 100-second tool timeout
- Preview with `--dry-run` to check inputs and destination without rendering. Approve replacement with `--force`. ZIP entries start at 001.html. Extract them together to follow the relative links in a crawl. JSON reports output, pages and bytes_written
