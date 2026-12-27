---
name: pastel
description: Convert colors, build palettes and gradients, simulate color blindness, or choose readable text colors.
---

# Pastel

Use explicit colors such as red or '#336699'. Screen picking and stdin are unavailable.
Read JSON output from `output`. Its line count is `lines` and its IEEE CRC-32 over UTF-8 bytes without the final newline is `crc32`.

- Use `list` to find named colors, `color` for HSL and `format` for hex, RGB or another representation
- Choose `distinct` for 2 to 64 contrasting series or `random` for ten samples
- Use `sort-by` to order a palette, `mix` for a midpoint and `gradient` for ten steps
- Use `gray` for a new tone, `to-gray` to preserve luminance, `lighten` or `darken` to adjust lightness
- Use `saturate` or `desaturate` to change intensity
- Use `rotate` for a hue shift, `complement` for the opposite hue and `set` to replace a channel
- Use `colorblind` to simulate a vision profile and `textcolor` for readable foreground text
- Use `paint` for ANSI text and `colorcheck` for a visual terminal test. Compare the panels yourself to assess 24-bit support
