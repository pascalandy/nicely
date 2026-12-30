---
name: calibre
description: Convert EPUB, PDF and local RSS feeds or list built-in Calibre recipes.
---

# calibre

Use Calibre 9.19.0 or newer with uv 0.14.0 or newer on Arch Linux.
The offline launcher needs the Python ebook-convert script and `/usr/bin/python3`.
Doctor checks for the script. Each command checks its version through uv.
Use trusted books only. Conversion may change pagination, fonts and layout.
Books must fit within 128 MiB and EPUB contents within 512 MiB expanded.
PDF conversion keeps page headers and footers to protect repeated lines.
Scanned PDFs may need OCR first. Check the text in the resulting book.

Run `ncly calibre epub-to-pdf book.epub book.pdf --dry-run` or
`ncly calibre pdf-to-epub book.pdf book.epub --dry-run` first.
The preview converts a private copy and checks the result without publishing it.
Remove `--dry-run` to save it. Add `--force` only to replace an existing file.

An occupied destination needs confirmation even in a preview. Use the same
flags for both calls. If the destination changes during rendering, inspect
it and choose a new path. Encrypted PDFs and unsupported page trees are
refused. EPUB books need a local manifest and XHTML reading order.

Use `ncly calibre list-recipes --json` to find the names and count of
built-in recipes. This reads the local catalogue. Web recipes that fetch articles from
remote feeds need downloads. This command only lists recipes.

A successful conversion returns `verified: true` after checking the structure
of the rendered book. This does not measure fidelity to the original.

## Read a local RSS feed offline

Run `ncly calibre feed-to-epub feed.xml news.epub --dry-run` first.
Remove `--dry-run` to publish. Use a single RSS channel in a local .xml or .rss
file. Limit the file to 8 MiB. Give the channel a title and 1 to 100,000 titled items. Each item
needs embedded text in description or content:encoded. The latter takes
precedence. Links and dates are optional. Old entries stay in feed order.

The command reduces basic HTML to text and normalizes whitespace. It refuses
images, media, styles, scripts, frames and unsupported markup or extensions.
It discards feed URLs and replaces item URLs with about:blank. The field
`links_neutralized` counts anchor targets removed from embedded text.
Calibre adds today's date and "This article was downloaded by calibre from
about:blank". No download is needed. The command checks the title and text
of every article in reading order before reporting `articles`.

Keep angle brackets out of channel and item titles. Article text can include
comparisons such as 5 < 6. Escape literal HTML entities once for HTML and
again for XML outside CDATA. The command rejects truncated tags, unfinished
comments and non-whitespace control characters in article text.
It removes soft hyphens and zero-width spaces and preserves ligatures.
Each article stays in one HTML file. Some readers struggle with large articles.
