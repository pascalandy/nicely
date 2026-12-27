---
name: exiftool
description: Read, change, copy, or remove the metadata of local photos, videos, and documents, such as Exif, GPS, IPTC, and XMP. Use to remove the location from a photo, fix or shift its date, add keywords or a copyright, geotag it from a GPS track, rename it by date, save its embedded preview, or compare the metadata of two files.
---

# exiftool

ExifTool 13.68 or newer and Perl are required. Both are free and need no account.
Each writing command saves a new file and keeps its input. It refuses an existing output without `--force` or a typed yes.

- Use `ncly exiftool read` first, to learn which group holds a tag, such as `IFD0:Artist`
- A read of named files needs a metadata record. An empty folder search can return no records
- Use `ncly exiftool export` for a report on many files, `format` for one line per file, and `plot` for a chart of numbers
- Use `ncly exiftool strip` before sharing a photo. It keeps the orientation and the color profile, unless `--everything` is set
- Use `ncly exiftool strip --group GPS` to remove only the GPS position. The names of places, such as `City`, stay
- Use `ncly exiftool set` to write, add to, or remove from tags. An empty value deletes the tag
- Use `ncly exiftool copy` to bring back the metadata that an editor lost
- Use `ncly exiftool shift` for a camera whose clock was wrong, and `geotag` for a position from a GPS track. Give `--utc-offset`, because most photos hold no time zone
- Use `ncly exiftool import` to write tags back from a JSON or CSV table
- Use `ncly exiftool sidecar` or `create` for a separate XMP file, such as for a format that ExifTool only reads
- Use `ncly exiftool rename` to copy a photo under its date
- Use `ncly exiftool extract` for an embedded preview or thumbnail, `dump` to study a damaged file, and `compare` for two files
- Use `ncly exiftool list` for the known names, and `database` for their details
- Use `ncly exiftool restore` to save the original that another run of ExifTool kept as `FILE_original`

A change to a PDF keeps the old values inside the file, so `strip` refuses a PDF.
ExifTool can drop a value that a format cannot hold. Then `set`, `strip`, `shift`, `geotag` and `create` fail and write no file.
`copy`, `import` and `sidecar` save the other tags. When `warning_count` is not 0, read the result to see what is missing.
A writing command refuses a damaged photo or video. A read, a report or an extraction does not check that a file is complete.
No command deletes the `_original` backups of ExifTool.
