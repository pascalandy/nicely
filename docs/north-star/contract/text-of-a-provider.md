# Text of a provider

A provider keeps its text in catalogs, in the format of core's. A catalog is one TOML file per language, named after its canonical BCP 47 tag, such as `en.toml` or `fr-CA.toml`. An external provider's catalogs sit in `ncly-<slug>.locales/` beside its manifest, and a first-party provider keeps them in `providers/<name>/locales/`. The `en` catalog is required. The files list the languages that the provider speaks, so the manifest declares none. `i18n.Load` reads `en.toml` up front and loads only the requested language or `en-XA` lazily. A translation that cannot be read is skipped, so its entries fall back to `en`.

Core renders a provider's help and completion descriptions from its manifest and catalogs, so help never starts it. `NCLY_LANG` carries the requested language as a language tag, such as `fr-CA` for `LANG=fr_CA.UTF-8`, and `en` when no source names a known language, as for `C` or `POSIX`. Core and each provider then pick their own closest catalog with the rule of [Configuration](configuration.md), and each falls back to `en` independently. For example, a French request shows core in French, and a provider that speaks only English in English. An entry that a catalog lacks falls back to its `en` entry. Under the pseudo-locale `en-XA`, core marks the text of a provider's `en` catalog as it marks its own.

## Catalog rules

`i18n.CheckCatalogs` runs in `just check` and `provider.Check` to refuse broken catalogs before merge:

- Every `en.toml` entry has a non-empty `description` for translators. An `en.toml` entry whose `other` form reads `.Count` or `.N` also has a non-empty `one` form.
- Every translation filename uses a canonical BCP 47 language tag. Non-canonical names such as `fr_CA.toml`, deprecated codes such as `in.toml`, and `en-XA.toml` are refused.
- A translation holds no extra key absent from `en.toml`. Missing keys are allowed here and fall back to English.
- Descriptions live only in `en.toml`. A translation may hold `description = "Same as English: <reason>"` only when at least one form equals English.
- When `en.toml` has a `one` form, a translation holds its language's CLDR plural forms. Indonesian, Chinese, Japanese, and Korean use `other` only. French, Spanish, Brazilian Portuguese, German, Italian, and Turkish use `one` and `other`, with optional Romance `many` for `fr`, `es`, `it`, and `pt`. Russian uses `one`, `few`, `many`, and `other`. Foreign plural forms are refused. When `en.toml` has only `other`, the translation has only `other`.
- The union of template fields across a translation's forms equals English's union. Unknown fields are refused. Every form holds every field, with two number exemptions. `.Count` or `.N` may be absent from `zero`, or from `one` when `one` means exact 1 (`en`, `es`, `de`, `it`, `tr`).
- A form equal to English is refused unless nothing translatable remains or an explicit exemption covers it. The check strips template actions, code spans, `--flags`, `<placeholders>`, numbers, punctuation, and terms from `sdk/i18n/glossary.toml`. An explicit exemption uses `description = "Same as English: <reason>"`.

## Release freshness

Each translation entry stores the SHA-256 `hash` of its English plural forms, ignoring `description`. `CheckCatalogs` ignores missing or stale hashes so development stays unblocked. `just catalogs release`, wired at the start of `scripts/release-check.sh`, refuses any absent language, missing entry, or stale hash across core, the SDK, and first-party providers.

For shared translation rules, per-language style guides, and the catalog workflow, see [Translation glossary](../../i18n/README.md).
