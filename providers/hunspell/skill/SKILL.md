---
name: hunspell
description: Check the spelling of a local text, HTML, XML, LaTeX, man page, or OpenDocument file, list or locate its misspelled words, correct it, find word stems, analyze word forms, list spelling dictionaries, and add words to a personal dictionary.
---

# hunspell

Hunspell 1.7.6 or newer is required. It is free and needs no account.
It ships without a dictionary. Install one with your package manager, such as `hunspell-en_us` on Arch Linux.
The default dictionary is `en_US`. Name another one, or a path without its extension, with `--dictionary`.

## Choose a command

- Use `ncly hunspell dictionaries` first, to see which dictionaries this machine holds
- Use `ncly hunspell check` for each misspelled word with its line, its column, and all suggestions
- Use `ncly hunspell list` for the bare misspelled words, and `accepted` for the correct ones
- Use `ncly hunspell lines` for whole lines that hold a mistake, or with `--correct` for lines without one
- Use `ncly hunspell locate` for the line and the first suggestion only
- Use `ncly hunspell entries` for a word list with one word per line
- Use `ncly hunspell fix` to write a corrected copy to a new file. Test with `--dry-run` first
- Use `ncly hunspell sed-script` to review the same corrections as a sed script
- Use `ncly hunspell stem` or `analyze` for the stems or the grammar data of each word
- Use `ncly hunspell suffixes` for the forms that a dictionary builds from one word
- Use `ncly hunspell trace` to see why a dictionary accepts or refuses a word
- Use `ncly hunspell learn` to add words to a personal dictionary, then pass that file with `--personal`

## Know the limits

- A misspelled word is a result, not a failure. The command exits 0, so read the counts
- `fix` always takes the first suggestion, which is often wrong for names. Run `check` first, and `learn` the names
- With a French or German dictionary, a word can include the period after it. Each suggestion then has that period too, so replace the whole word. Leave the period out for `learn`
- A word after periods, such as `...hello`, counts as wrong with these dictionaries. `fix` leaves it
- A line of the sed script replaces every match on its line, also inside a longer word. Prefer `fix`
- `fix` changes HTML entities, such as `caf&eacute;`, only in part. Review HTML results
- Text must be UTF-8. Convert other files first
- The personal dictionary of the user in the home folder is never read. Only `--personal` adds words
- `HUNSPELL_UNSUPPORTED_CHARACTERS` warns that words with such characters got no check
- In a zipped OpenDocument file, line numbers refer to its inner `content.xml`. `fix` refuses such a file
