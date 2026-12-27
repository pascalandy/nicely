---
name: shotscraper
description: Capture trusted local HTML offline with Playwright Chromium, inspect its rendered content or record a short video.
---

# Shot-scraper

Use a disconnected network namespace with only loopback and a hermetic Playwright Chromium installation.
Supply trusted, self-contained local HTML. Page scripts run with browser access to local resources.
No login, key or fee is needed. Run with `--dry-run` first to check paths without starting a browser.
Each command takes the input page and destination file. Use `--force` only to replace that file.

- Use `shot` for a 1280 by 720 PNG or `crop` with a third argument such as `'#box'` for the first matching element
- Use `multi` for a ZIP of 320 by 180 and 640 by 360 PNGs or `video` for a WebM scene with a one-second pause
- Use `mp4` for an H.264 copy of the scene. It requires ffmpeg with libx264. MP4 conversion remains unverified
- Use `html` for the rendered DOM, `pdf` for printing or `accessibility` for a JSON snapshot
- Use `javascript` only when explicitly asked to run the supplied expression. Pass it as the third argument, for example `ncly shotscraper javascript page.html result.json 'document.title' --dry-run`. Review the code first. It executes in the page and must return a JSON value
- Use `requests` for JSON lines, `har` for a browser archive or `extract` for a ZIP containing the archive and extracted resources. These files can include local paths and page contents
