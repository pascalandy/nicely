---
name: scanimage
description: Scan a paper page or a stack of pages from a scanner of this machine into image files, find the scanners, and check the options of a scanner such as color and resolution.
---

# scanimage

`scanimage` 1.4.0 or newer, from `sane-backends`, is required. It needs no account, key, or payment.

- Use `ncly scanimage devices` to find the name of a scanner. Every other command needs that name
- Use `ncly scanimage options` to see what a scanner accepts, such as its modes, resolutions, and paper sources. Names and values differ between scanners
- Use `ncly scanimage check` to try settings without a scan. A value can make other options active or inactive, so the order of `--set` matters
- Use `ncly scanimage scan` for one page
- Use `ncly scanimage batch` for a document feeder, with one numbered file per page. Prefer `--until-empty` with a feeder, and `--count` for a scanner that never reports an empty feeder

A real scan moves the paper, so run `--dry-run` first. It opens the scanner and checks the settings, but it cannot see whether a page is loaded.
Read `adjusted` in each answer. A scanner can change a value to the nearest one that it accepts, and still scan.
`x` and `y` are the width and height of the area. `l` and `t` are its left and top edges. Most scanners use millimeters.

When a batch stops early, the pages before the fault stay saved. Scan the rest with a higher `--start`, never the whole stack again.
A scan that takes longer than `--timeout` stops. Raise it for a high resolution or a long stack.

Only scanners that are connected to this machine work. Names that lead to a scan server or the network are refused.
`skipped_backends` names the backends that `devices` did not ask, because they can use the network. You can still pass the name of a local scanner of such a backend.
For a PDF, scan to images first, then use another tool.

Pass `--device test` to try each command without a scanner. This simulated scanner sometimes hangs, unless you add `--set read-limit=yes --set read-limit-size=100`.
