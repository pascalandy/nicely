---
status: accepted
---

# D086 Translate the docs and keep the CLI in English

## Context

Translations of the whole CLI into 12 languages were written, then closed without a merge.
Providers hold about 80 percent of that text, so each new provider would add work in every language.
A translated core beside English providers would mix two languages in one help page.
Agents act on codes and JSON, which stay in English.
The four pages hold about a tenth of the words, and serve a reader before the first command.

Comparable tools agree. `gh`, Docker, Terraform, and cargo show English only.
The Rust compiler [stopped its translation work](https://github.com/rust-lang/rust/issues/132181) because it slowed contributors.
Dify and Starship keep one folder per language for their docs, with a line of links in the README.

## Decision

Decided 2026-12-24 by Pascal.

1. `ncly`, the SDK, and every official provider show English only
2. Four pages speak other languages: `README.md`, `installation.md`, `keys.md`, and `how-nicely-works.md`
3. Each language has one folder in `docs/translations/`, with file names in that language. It sits beside the type folders of [D087](D087-page-type-folders.md), because each language mixes page types. [Translations](../../how-to/translations.md) holds the steps. `README.md` keeps its name, because GitHub shows it with the folder
4. Canadian French (`fr-CA`) and Latin American Spanish (`es-419`) come first. Another language waits until Pascal has read these two
5. References, specs, decisions, skills, and contributor pages stay in English
6. A stale translation blocks a release, never a pull request
7. The language line names each language in that language, without a flag

**Rejected.** The type folders inside each language, which would put English names around four pages.
English file names in each folder, because a reader then opens a French page through an English name.
A translated core with English providers, for the mixed help page.
One `README.<language>.md` per language at the root, which leaves no place for the other pages.
Translated references, because `providers.md` changes with each provider.

## Consequences

**Revises.** [D012](D012-translatable-from-day-one.md): text stays in catalogs, but Nicely ships no translated catalog.
[D026](D026-english.md): `docs/translations/` holds other languages.
