---
name: chromium
description: Print local HTML to PDF, capture a PNG screenshot, or save the DOM after JavaScript runs.
---

# Chromium

Chromium runs locally for free without an account or key. Use trusted, self-contained HTML only.
Each render uses a fresh profile and blocks host resolution. This is no substitute for network isolation.
A dry run checks paths and prerequisites without executing scripts.

- Use `ncly chromium pdf` for printable pages that need JavaScript
- Use `ncly chromium png` for the visible 1280 by 720 viewport
- Use `ncly chromium dom` for the serialized HTML after loading. Later asynchronous changes may be absent
