---
name: sdcv
description: List local StarDict dictionaries, look up words and search definitions offline.
---

# Local dictionaries

Use `sdcv list` to find the book names and word counts in a trusted local StarDict folder.
Use `sdcv lookup` for one word or expression at a time. Restrict the search to a listed book when its meaning matters.
An ordinary lookup can suggest similar spellings. Choose exact lookup to disable that fallback.
Use `fuzzy:appl` for similar spellings, `a*le` or `a?ple` for patterns and `|fruit` to search definitions.
Quote these expressions in a shell. Explicit patterns still apply in exact mode.
A miss returns zero entries. Several books may return the same entry.
An entry with no displayable text has an empty definition, for example an audio-only entry.

Access is open. No account, payment or network is needed. Provide your own dictionaries.
Use a dedicated folder with enough temporary space for a private copy of the dictionary files.
