# German (`de`)

How should Nicely text be translated into German?

This guide extends the shared rules in [README.md](README.md) for `de`.

## Register and address

Use formal `Sie` (`Sie`, `Ihr` capitalized), the standard register for professional German command-line tools.
Prefer neutral, pronoun-free phrasing in errors and status lines, and formal `Sie` imperatives in hints.

## Grammar and real examples

- **Command summary:** Infinitive phrase with final verb, capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Schlüssel eines Dienstes im Schlüsselbund speichern`
- **Flag summary:** Infinitive phrase or concise noun phrase, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Geplante Effekte und ausstehende Prüfungen ohne Ausführung anzeigen`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Dienst des Schlüssels, z. B. deepgram`
- **Hint:** Imperative sentence in formal `Sie` form, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Übergeben Sie --force, um die Datei zu ersetzen, oder wählen Sie einen anderen Ausgabepfad.`
- **Error:** Direct declarative statement with neutral agreement around placeholders, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `Kein Schlüssel für {{.Service}} in {{.Variable}} oder im Schlüsselbund.`
- **Dry-run result:** `Würde` + infinitive or `Geplant:` phrasing, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `Würde einen Schlüssel für {{.Service}} im Schlüsselbund speichern.`

## Typography

- **Quotes:** Use German quotes (`„Wert“`) in prose text, and straight ASCII quotes only inside literal command syntax.
- **Spaces:** Put no space before `:`, `;`, `!`, or `?`. Put a space inside abbreviations like `z. B.`.
- **Colons:** Attach `:` directly to the preceding word (`Fehler[{{.Code}}]:`, `Hinweis:`).
- **Ellipsis:** Use `…` (`U+2026`). Attach directly to truncated words (`Wert…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1.234,5` (dot grouping, comma decimal). Keep SI units `B`, `kB`, `MB`, `GB`, `TB` and `ms`, `s`, `min`, `h` after a space (`1,5 MB`). Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Write each heading in capitals, as `en.toml` does. Keep umlauts (`Ä`, `Ö`, `Ü`) and write `SS` for `ß` (`GLOBALE OPTIONEN`, `LAUF`, `STATUS`, `EINGABEN`).

## Confirmation

- `confirm.choices`: `[j/N]`
- `confirm.yes`: `j, ja`

ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR forms: `one`, `other`. German has no `many` form.

- `one` covers exact integer `1` (`1 Datei`).
- `other` covers `0`, decimals, and `2` or more (`0 Dateien`, `1,5 Dateien`, `2 Dateien`).
- **Trap:** Decimals like `1,5` take `other`, not `one`. Keep `{{.Count}}` in both forms for clarity.

## Terms

| English | `de` | Note |
|---|---|---|
| command | `Befehl` | |
| subcommand | `Unterbefehl` | |
| flag | `Option` | Prefer `Option` over `Flag` |
| switch | `Schalter` | Boolean flag without a value |
| argument | `Argument` | Cognate; use `Same as English:` if standalone |
| provider | `Anbieter` | |
| domain | `Domäne` | |
| slug | `Slug` | Nicely machine identifier |
| manifest | `Manifest` | Cognate; neuter `das Manifest` |
| bundled | `integriert` | As in `in ncly integriert` |
| skill | `Skill` | Distinct from `Fähigkeiten` (capabilities) |
| usage | `Aufruf` | Heading: `AUFRUF` |
| default | `Standard` | Value: `Standardwert`; phrase: `standardmäßig` |
| config | `Konfiguration` | |
| shared config | `gemeinsame Konfiguration` | |
| local config | `lokale Konfiguration` | |
| key | `Schlüssel` | API or encryption key; not `Passwort` |
| keychain | `Schlüsselbund` | |
| environment variable | `Umgebungsvariable` | |
| grant | `Freigabe` | Verb: `freigeben` |
| revoke | `widerrufen` | Noun: `Widerruf` |
| confirmation | `Bestätigung` | |
| overwrite | `überschreiben` | |
| password | `Passwort` | Distinct from `Schlüssel` |
| encryption | `Verschlüsselung` | |
| dry run | `Testlauf` | |
| pending check | `ausstehende Prüfung` | |
| run | `Ausführung` | Short table header: `LAUF` |
| run ID | `Ausführungs-ID` | |
| record | `Aufzeichnung` | Distinct from log (`Protokoll`) |
| lock | `Sperre` | |
| timeout | `Zeitlimit` | |
| exit code | `Exit-Code` | Preferred over `Rückgabecode` |
| input | `Eingabe` | File: `Eingabedatei` |
| output | `Ausgabe` | File: `Ausgabedatei` |
| regular file | `reguläre Datei` | |
| stage | `bereitstellen` | Temporary staging before atomic publish |
| publish | `veröffentlichen` | Final atomic move to destination |
| cache | `Cache` | Masculine; cognate |
| prerequisite | `Voraussetzung` | |
| check | `Prüfung` | Verb: `prüfen` |
| doctor report | `Doctor-Bericht` | Keep `doctor` command name untranslated |
| hint | `Hinweis` | Label: `Hinweis:` |
| warning | `Warnung` | Label: `Warnung[{{.Code}}]:` |
| error | `Fehler` | Label: `Fehler[{{.Code}}]:` |
| archive | `Archiv` | |
| compression level | `Kompressionsstufe` | |
| lossless | `verlustfrei` | |
| container | `Container` | Cognate; use `Same as English:` if standalone |
| stream | `Stream` | Preferred over `Datenstrom` |
| track | `Spur` | Audio, video, or subtitle track |
| frame | `Einzelbild` | Video frame; use `Frame` for Zstd/FLAC frames |
| frame rate | `Bildrate` | |
| sample rate | `Abtastrate` | |
| subtitle | `Untertitel` | Invariant plural |
| chapter | `Kapitel` | Invariant plural |
| codec | `Codec` | Masculine; cognate |
| encoder | `Encoder` | Preferred over `Kodierer` |
| decoder | `Decoder` | Preferred over `Dekodierer` |
| bitrate | `Bitrate` | Cognate; feminine `die Bitrate` |
| preset | `Voreinstellung` | Distinct from `Standardwert` |
| filter | `Filter` | Masculine; cognate |
| transcode | `transkodieren` | |
| metadata | `Metadaten` | Always plural |
| attachment | `Anhang` | |
| sidecar | `Begleitdatei` | Sibling subtitle or metadata file |
| transcript | `Transkript` | |
| page | `Seite` | |

### Additional terms

Recurring terms settled across core and providers:

| English | `de` | Note |
|---|---|---|
| service | `Dienst` | |
| item | `Element` | Heading: `ELEMENTE` |
| state folder | `Zustandsordner` | |
| component | `Komponente` | |
| capability | `Fähigkeit` | Distinct from `Skill` |
| completion | `Vervollständigung` | Shell completion |
| endpoint | `Endpunkt` | |
| report | `Bericht` | |
| pass (check) | `OK` | Encoding pass: `Durchgang` |
| warn (check) | `Warnung` | |
| fail (check) | `Fehler` | |
| pending | `ausstehend` | Pending line prefix |
| batch | `Stapelverarbeitung` | |
| worker | `Worker` | Background worker |
| handler | `Handler` | Protocol or event handler |
| frontmatter | `Frontmatter` | Markdown metadata block |
| timeline | `Zeitleiste` | |
| queue | `Warteschlange` | |
| clip | `Clip` | Video or timeline clip |
| layer | `Ebene` | |
| transition | `Übergang` | |
| crop | `Zuschnitt` | Verb: `zuschneiden` |
| aspect ratio | `Seitenverhältnis` | |
| pixel format | `Pixelformat` | |
| bit depth | `Bittiefe` | |
| filtergraph | `Filtergraph` | |
| dictionary | `Wörterbuch` | Zstandard compression dictionary |
| tune | `Feinabstimmung` | Codec tuning option |
| annotation | `Anmerkung` | PDF annotation |
| form | `Formular` | PDF form |
| cross-reference | `Querverweis` | PDF xref table |
| linearization | `Linearisierung` | Fast web view for PDF |
| keyframe | `Keyframe` | |
| playlist | `Wiedergabeliste` | |
| muxer / demuxer | `Muxer` / `Demuxer` | |
| refiner | `Refiner` | Subliminal subtitle refiner |
