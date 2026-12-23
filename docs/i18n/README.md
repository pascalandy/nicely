# Translation glossary and workflow

How does Nicely's text get translated?

This folder holds the shared translation rules and one style guide per released language.
For catalog file layout, lazy loading, and the mechanical rules enforced by `i18n.CheckCatalogs`, see [Text of a provider](../north-star/contract/text-of-a-provider.md).
For language selection, fallback, number formatting, and ISO 8601 dates, see [Configuration](../north-star/contract/configuration.md).
For interactive prompts and confirmations, see [Modes](../north-star/contract/modes.md).

## Released languages

Core, the SDK, and every first-party provider ship English (`en`) plus these twelve translations:

| Tag | Language | Guide |
|---|---|---|
| `fr-CA` | Canadian French | [fr-CA.md](fr-CA.md) |
| `es` | Spanish | [es.md](es.md) |
| `pt-BR` | Brazilian Portuguese | [pt-BR.md](pt-BR.md) |
| `de` | German | [de.md](de.md) |
| `it` | Italian | [it.md](it.md) |
| `tr` | Turkish | [tr.md](tr.md) |
| `id` | Indonesian | [id.md](id.md) |
| `ru` | Russian | [ru.md](ru.md) |
| `zh-Hans` | Simplified Chinese | [zh-Hans.md](zh-Hans.md) |
| `zh-Hant` | Traditional Chinese | [zh-Hant.md](zh-Hant.md) |
| `ja` | Japanese | [ja.md](ja.md) |
| `ko` | Korean | [ko.md](ko.md) |

Each language guide uses the same shared English term list in the same order.
When a guide would pass the file size limit, its term table lives in `docs/i18n/<tag>/terms.md`.

## Shared rules

Translate for meaning so a native CLI user acts correctly on every message.
Follow your language guide for register, typography, and vocabulary, and apply its summary grammar consistently across core and all providers.
If an English entry is wrong or ambiguous, flag it in your report instead of guessing silently.

### What never changes

Never translate a word or syntax token that the user must type or that a tool expects literally.
Keep these tokens verbatim:

- Template actions and field names, such as `{{.Path}}` or `{{.Count}}`
- Inline code spans, command names, subcommands, and flags, such as `ncly auth login` or `--dry-run`
- Placeholders in angle brackets, such as `<file>` or `<run-id>`
- Error and warning codes, such as `USAGE_INVALID` or `AUTH_MISSING`
- Environment variables, config table and key names, file paths, and URLs
- Enumerated flag values that the user types, such as `png`, `jpeg`, `raw`, or `filtered`
- Brand, tool, format, and unit terms listed in [sdk/i18n/glossary.toml](../../sdk/i18n/glossary.toml)

### Template fields

Keep every `text/template` action valid and preserve the exact field names from `en.toml`.
Every plural form of an entry must keep every template field from the English union.
Only `.Count` and `.N` may be omitted in `zero`, or in `one` when `one` means exact 1 (`es`, `de`, `it`, `tr`).
Prefer keeping `{{.Count}}` and `{{.N}}` in every form unless your language guide says otherwise.

### Plurals

Write every plural form that your language requires in CLDR for its real numbers.
Do not copy the English `one` assumption into languages where `one` covers more than 1.
For example, `fr-CA` and `pt-BR` use `one` for 0 and 1, and `ru` uses `one` for 21 and 31.
Languages with `other` only (`id`, `zh-Hans`, `zh-Hant`, `ja`, `ko`) must omit all other plural keys.
See [Text of a provider](../north-star/contract/text-of-a-provider.md#catalog-rules) for the exact CLDR check rules.

### Neutral agreement around values

A sentence built around `{{.Path}}`, `{{.Service}}`, `{{.Domain}}`, or another value must stay grammatical for any runtime value.
Avoid gender, case, number, or particle agreement attached directly to an unknown placeholder.
Place a local head noun before or after the placeholder and inflect that noun instead.

### Headings

Write headings in capitals inside each catalog wherever `en.toml` writes them in capitals, such as table headers and section headings.
Follow your language's casing rules, such as dotted `İ` and dotless `I` in Turkish.
Languages without letter case leave headings in their natural script.
Nicely code never changes the case of translated text.

### Confirmations

Every language sets `confirm.choices` to its local prompt with the default `No` choice in uppercase, such as `[o/N]`.
Every language sets `confirm.yes` to its lowercase comma-separated affirmative replies, such as `o, oui`.
ASCII `y` and `yes` always work in code across all languages, so no local affirmative reply may collide with a local `No` word.
When `confirm.choices` stays `[y/N]` to avoid IME switching, pair it with an explicit `Same as English:` exemption.

### Exemptions from the English rule

`i18n.CheckCatalogs` refuses a translated form equal to English when translatable text remains after stripping glossary and literal tokens.
When a value is legitimately identical to English, such as a real cognate or a kept term, add an explicit exemption:

```toml
description = "Same as English: <reason>"
```

Use this exemption only for genuine cognates, kept terms, or ASCII prompt choices, never to leave text untranslated.
Never add any other `description` field to a non-English catalog; translator descriptions live only in `en.toml`.

### Punctuation and typography

Follow the quote, spacing, colon, ellipsis, and number conventions on your language's page.
Never use an em dash in translated catalogs or in documentation prose.
In these documentation files, place localized quotes and sample strings inside code spans.

## Workflow

Translate catalogs manually, message by message, using the translator description in `en.toml`.
Never use a machine translation service, a word-substitution script, or raw English copies.

1. List missing or stale entries for one language and owner:

```bash
just catalogs todo <lang> <owner>
```

2. Translate `sdk` and `core` first to establish shared vocabulary, then translate each provider in `providers/`.
3. Record any recurring term decision in `docs/i18n/<tag>.md` (or `docs/i18n/<tag>/terms.md`) so the term stays consistent everywhere.
4. Write the translated entries to a scratch TOML file outside the repository, then merge and validate them:

```bash
just catalogs apply <lang> <owner> <scratch-file>
```

`just catalogs apply` merges entries in `en.toml` order, stamps each entry's SHA-256 `hash`, and refuses any entry that fails `i18n.CheckCatalogs`.

5. Confirm that no entries remain for that language by running `just catalogs todo <lang>`.
6. Audit all automatic and explicit English exemptions with `just catalogs exceptions`.
7. Check completeness and freshness across every owner and all twelve translations with `just catalogs release`.
8. Have an independent reviewer who did not write the translation check every catalog against `en.toml` and `docs/i18n/<tag>.md`.

The independent review checks meaning, preserved negations, template fields, plural boundaries, term consistency, register, typography, and justified exemptions.
