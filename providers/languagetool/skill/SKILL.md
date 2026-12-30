---
name: languagetool
description: Check grammar and analyze local text with LanguageTool.
---

# LanguageTool

Local checks are free and require no account. Use UTF-8 files without NUL bytes.
For bilingual checks, put one source and one translation on each row, separated by a tab.
The default source language is French.
Use a regional code for spelling checks. Detection may miss the region.
Review corrections before using them. A suggestion can change the meaning.
Allow up to 90 seconds per command. Split large folders or line batches if they time out.
Use only trusted folders for recursive checks. Reports can include the input text.

- Use `check` to report grammar and spelling matches with offsets and suggestions
- Use `languages` to list installed language codes and names
- Use `detect` to identify the language and check the text
- Use `tags` to show sentences and part-of-speech tags
- Use `unknown` to report words the tagger does not recognize
- Use `bitext` to check tab-separated source and translation pairs
- Use `profile` to measure analysis and rule execution times
- Use `analyze` to show grammar findings with the tagger and disambiguation trace
- Use `apply` to preview automatic corrections without changing the file
- Use `tree` to check regular files recursively by path, skipping symlinks
- Use `lines` to check lines independently without cross-paragraph rules

Read offsets and lengths in UTF-16 code units. A successful check can still find errors.
The count measures findings except for languages (codes), tags (sentences), unknown
(words), profile (rules) and apply (Unicode characters including line breaks).

Run `ncly describe languagetool check --json` (or any subcommand) for exact flags and result schemas.
