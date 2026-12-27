---
name: marpcli
description: Convert Markdown presentations to HTML, PDF, PowerPoint, PNG or JPEG slides, or presenter notes.
---

# Marp CLI

Marp runs locally for free without an account. Only HTML and themed HTML work without Chromium. Use a self-contained deck with embedded images and no local or remote dependencies. Local file access stays disabled in the browser.

- Use `ncly marpcli html` to make an HTML slide deck
- Use `ncly marpcli pdf` to print slides to PDF
- Use `ncly marpcli annotated` to make a PDF with presenter notes and bookmarks
- Use `ncly marpcli pptx` to make a PowerPoint file with one image per slide
- Use `ncly marpcli image` to save the first slide as PNG or JPEG
- Use `ncly marpcli images` to save numbered PNG or JPEG slides in a ZIP file
- Use `ncly marpcli notes` to extract presenter notes as text. The deck must contain notes, such as `<!-- Speak slowly -->`
- Use `ncly marpcli theme` to style HTML slides with a built-in theme or local CSS

PowerPoint text is part of the image. Keep the Markdown to edit it. Choose default, gaia, uncover or a CSS file for themed HTML. Gaia uses local fallback fonts. Run from a directory without a file named after the chosen built-in theme. Preview the destination with `--dry-run` before replacing a file.

The Chromium check looks for `chromium` on PATH. The install instructions cover Arch Linux. A macOS Chromium installation has not been verified.
