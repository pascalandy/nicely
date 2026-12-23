# D012 Make every word of core translatable from day one

Decided 2026-10-05. Core uses go-i18n catalogs with descriptions in `en.toml`. Extensions own their catalogs. English ships first; Canadian French follows in [COR-102](../../../plan/waves/W29-i18n.md). The package comment of [sdk/i18n](../../../sdk/i18n/i18n.go) owns catalog use, and [the scenario rules](../../../testdata/script/README.md) own pseudo-locale scenarios from M00.

[plan/01-project.md](../../../plan/01-project.md) expands translation to 12 languages across `W29` (`fr-CA`), `W31` (7 Latin and Cyrillic languages), and `W32` (4 CJK languages).

`i18n.CheckCatalogs` compares each translation with `en.toml` in `just check`. It enforces canonical tag names, no extra keys, per-language CLDR plural rules, template field parity, and untranslated detection against `sdk/i18n/glossary.toml`. Descriptions stay in `en.toml`, except `"Same as English: <reason>"` exemptions. In `go-i18n` v2, omitted Romance `many` forms are accepted through the `other` fallback. Russian requires `one`, `few`, `many`, and `other`; CJK and Indonesian use `other` only.

A missing key falls back to English. A stale translation, whose `hash` no longer matches, still shows until the release gate refuses it. The release gate (`just catalogs release` in `scripts/release-check.sh`) refuses absent languages, missing entries, and stale hashes across core, SDK, and first-party providers. `i18n.Load` reads `en.toml` up front and loads other languages or `en-XA` lazily. `Match` stays strictly within the same language and script.

**Why.** Early translation avoids revisiting every string and format. A pseudo-locale exposes missing strings and truncated layouts. Per-language CLDR plural checks catch missing forms such as Russian `few` and `many`, and accept `other`-only languages such as Japanese. Lazy loading keeps `ncly --help` fast with twelve languages.

**Rejected.** A string-literal check alone cannot prove layout. Eager loading of all catalogs doubled startup time.
