---
name: phockup
description: Preview or copy local photos and videos into folders by capture date, optionally for a date range.
---

# Phockup

Phockup runs locally without a network, account or payment. Put Phockup, ExifTool and Perl on PATH.

- Use `ncly phockup preview` to inspect source and destination pairs before copying. Choose a new destination outside the input tree with an existing parent
- Use `ncly phockup copy` after a dry run. Originals stay in place. A date range includes both endpoints and keeps undated media in `unknown`. An empty selection creates nothing
- Supply a tree of regular photos and videos without links or sidecars. Split files with colliding planned names into separate batches. All three modes refuse duplicate destinations with `PHOCKUP_COLLISION` (exit 2)
