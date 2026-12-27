---
name: atomicparsley
description: Inspect MP4 atoms and brands, edit iTunes, 3GPP, ISO, UUID and ID3 tags, and extract artwork or attachments.
---

# AtomicParsley

Use this local tool without an account. Start with `show` for brands, schemes, tags and picture counts.
Use `tree` for atom paths, sizes and offsets.
Use `list` for genre, genre-movie-id, genre-tv-id, stik, ratings, language, id3frames or imagetype.

Use `set` to write multiple iTunes tags, covers, reverse DNS fields and UUID text together.
Use `--sort-order FIELD=VALUE` for artist, albumartist, composer, show, album or name.
Pair `--tag NAME=VALUE` with `--domain`. Use `--uuid NAME=TEXT` for a four-character name.
Repeating a name in one call supplies multiple values. A later call replaces those values only in the specified domain.
Use `--bpm` for whole numbers from 1 to 65535.
Use `--tagtime timestamp` for the current UTC time.
Use `set-3gp` for localized assets, `set-iso` for copyright and `set-id3` for frames such as `--frame APIC=cover.png`.

Use `delete` with tag flag names, including `sort-order=artist`, `uuid=abcd` or `tag=NAME` with a domain.
Use `remove` for a metadata atom path, `clear` for iTunes tags and `clear-art` for cover art.
Append `:lang=eng` to a localized atom path to remove only English. A bare path removes every translation.
Use `clean` for foobar2000 tags, `compact` for padding and `ipod` for compatible AVC video.

Use `embed` to attach a file with an extension. Use `extract-file` for one named attachment.
Use `extract-files` for the only attachment or a ZIP archive of multiple attachments.
Use `extract-art` or `extract-picture` for the first cover or ID3 picture. Use `dump` for the raw movie user data atom.

Preview a separate destination with `--dry-run`. Use `--force` only for an authorized replacement.
Both modes reject edits that would leave the metadata and padding unchanged.
If ATOMICPARSLEY_OUTPUT_CONFLICT occurs, inspect the changed destination before trying again.

Inspect fragmented MP4 files with `show` and `tree`. Remux them before writing because AtomicParsley can break fragment offsets.
Convert QuickTime movies to a supported MPEG-4 brand first.
Short iTunes text fields accept up to 255 characters. Use lyrics or a long description for longer text.
The iPod preset requires AVC Baseline at level 3.0 or lower and 301 to 1200 macroblocks.
