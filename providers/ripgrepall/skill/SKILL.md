---
name: ripgrepall
description: Search the text inside local PDF, Word, EPUB, and HTML files, zip and tar archives, SQLite databases, and the subtitles and tags of videos and music. Give the matching lines, count them, or list the files with or without a match.
---

# Search local documents

ripgrep-all is free and local. It needs no account or key. It also needs ripgrep, Pandoc, Poppler, and FFmpeg.

## Choose a command

- `ncly ripgrepall search <regex> <file or folder>` gives each matching line. A line of a PDF starts with its page, and a line of an archive starts with the name of the file inside
- `exists` says 1 or 0. `count` gives the matching lines of each file, `occurrences` each match, and `stats` only the totals
- `matching` and `unmatched` list the files with and without a match. `files` lists what a search would read
- `adapters` names the extractors, `types` the file types of ripgrep, and `schema` the configuration of ripgrep-all

## The regular expression

- Write `(?i)` first to ignore the case, as in `(?i)invoice`
- Put a backslash before a character such as `.` or `(` to search for it
- Put `--` before a regular expression that starts with a hyphen

## Reading the answer

- A count of 0 is a success. Read `skipped` before you say that a text is absent
- `skipped` lists the damaged, locked, or closed files of a folder, with a reason and the warning `RIPGREPALL_FILES_SKIPPED`. The other files still give their results
- One damaged file as the input gives `RIPGREPALL_FILE_UNREADABLE`
- A cut MP4, music, or text file can look complete. A scanned PDF holds no text, so nothing matches
- A character that is not UTF-8 becomes `�`

## Not searched

- Hidden files, and files that a `.gitignore` names, when the input is a folder. Give such a file by its own path
- Photos and other binary files, when the input is a folder. `unmatched` does not list them either. A binary file that you name is searched
- Links to other files or folders inside a folder
- Email files. The mail extractor is off
