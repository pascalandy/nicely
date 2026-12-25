# Translations

How is the documentation translated, and how do you update a translation or add a language?

`ncly` speaks English, and four pages of its documentation speak other languages. [D086](../explanation/decisions/D086-translate-the-docs.md) says why.

| Folder in `docs/translations/` | Language | Reader | Rules |
|---|---|---|---|
| `fr-CA/` | Canadian French | `vous` | Keep the word provider |
| `es-419/` | Latin American Spanish | `usted` | Write `proveedor` for provider, and `agregar` instead of `añadir` |

Each folder translates the same four pages. It has no folder per page type, because the four type names are English. The name of each file is in its language, without accents: `cles-et-acces.md` translates `keys.md`.
`README.md` keeps its name, because GitHub shows it with the folder. The first line of each page names its English page.
Keep `core` and `skill` in English in every language.
Say in the translated `README.md` that `ncly` and every other page stay in English. On the other pages, say so at each link to an English page, or once at the top.

The English pages are `README.md` at the root of the repository, `installation.md` and `keys.md` in `docs/how-to/`, and `how-nicely-works.md` in `docs/explanation/`.

## Update a translation

1. Run `just translations`, which lists each page whose English page changed
2. Find what changed since the last stamp. `git log -1 -S "$(head -n 1 <translated page>)" --format=%h -- <translated page>` gives its commit, and `git diff <commit> -- <English page>` shows the change
3. Translate that change, and leave the code blocks as they are in English
4. Run `just translations --stamp docs/translations/<language>/<page>`
5. [Check the result](#check-the-result)

The stamp writes the digest of the English page on the first line of the translation. Stamp a page only after you translate its change.
`just release-check` refuses a stale page. `just check` accepts one, so a change to an English page never waits for its translations.

## Add a language

1. Create a folder named after the language tag, such as `docs/translations/pt-BR/`, and translate the four pages into it. Name each file in that language, and start it with its English page, such as `<!-- of docs/how-to/keys.md -->`
2. Link to the pages of the same language where they exist, and to the English page elsewhere. Copy the other paths from an existing language
3. Add the language at the end of the language line of each version of the four pages, English included. Write its own name, without a flag. Each page shows its own language in bold, and English stays first
4. Add its row to the table above
5. Run `just translations --stamp` with its four pages. The digest ignores the language line, so the other languages stay current
6. [Check the result](#check-the-result)

## Check the result

Ask an agent that did not translate the pages to read each sentence beside its English source. Then run:

```bash
just translations
just limits --base origin/main
just check
```

`just check` refuses a missing page or language link. In a current translation, it also refuses a code block or a heading level that differs from English.
`just check` and `just limits` hold for every language: straight quotes, no em dash, and at most 25 words per sentence.
