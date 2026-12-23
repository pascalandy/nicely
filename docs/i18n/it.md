# Italian (`it`)

How should Nicely text be translated into Italian?

This guide extends the shared rules in [README.md](README.md) for `it`.

## Register and address

Use impersonal or neutral wording throughout, avoiding both informal `tu` and formal `Lei` pronouns.
Use infinitive instructions in hints and nominal or passive constructions in errors and reports.

## Grammar and real examples

- **Command summary:** Infinitive phrase, capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Salvare la chiave di un servizio nel portachiavi`
- **Flag summary:** Infinitive phrase or concise noun phrase, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Mostrare gli effetti previsti e i controlli in sospeso senza eseguire`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Servizio della chiave, ad esempio deepgram`
- **Hint:** Infinitive instruction sentence, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Passare --force per sostituire il file oppure scegliere un altro percorso di output.`
- **Error:** Direct declarative statement with neutral agreement around placeholders, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `Nessuna chiave per {{.Service}} in {{.Variable}} o nel portachiavi.`
- **Dry-run result:** Conditional verb (`Salverebbe`, `Scriverebbe`) or planned action phrase, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `Salverebbe una chiave per {{.Service}} nel portachiavi.`

## Typography

- **Quotes:** Use straight double quotes (`"valore"`) in CLI output for clarity across terminals.
- **Spaces:** Put no space before `:`, `;`, `!`, or `?` (`Sostituire il file?`).
- **Colons:** Attach `:` directly to the preceding word (`errore[{{.Code}}]:`, `suggerimento:`).
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`valore…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1.234,5` (dot grouping, comma decimal). Keep SI units `B`, `kB`, `MB`, `GB`, `TB` and `ms`, `s`, `min`, `h` after a space (`1,5 MB`). Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Match `en.toml` capitalization: sentence case where English uses sentence case (`Opzioni globali`), and accented all capitals where English uses all capitals (`ESECUZIONE`, `STATO`, `COMANDO`).

## Confirmation

- `confirm.choices`: `[s/N]`
- `confirm.yes`: `s, sì, si`

Both accented `sì` and unaccented `si` confirm, and ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR forms: `one`, `other`. Optional form: `many` (exact millions; may be omitted and falls back to `other`).

- `one` covers exact integer `1` (`1 file`, `1 pagina`).
- `other` covers `0`, decimals, and `2` or more (`0 file`, `1,5 file`, `2 pagine`).
- **Trap:** Foreign loanwords used in Italian stay invariant in plural (`2 file`, `2 codec`, never `2 files`).

## Terms

| English | `it` | Note |
|---|---|---|
| command | `comando` | |
| subcommand | `sottocomando` | |
| flag | `opzione` | |
| switch | `interruttore` | Boolean flag without a value |
| argument | `argomento` | |
| provider | `fornitore` | |
| domain | `dominio` | |
| slug | `slug` | Masculine; Nicely machine identifier |
| manifest | `manifesto` | Or `manifest` |
| bundled | `integrato` | As in `integrato in ncly` |
| skill | `skill` | Distinct from `capacità` (capabilities) |
| usage | `utilizzo` | Heading: `Utilizzo` |
| default | `predefinito` | Phrase: `per impostazione predefinita` |
| config | `configurazione` | |
| shared config | `configurazione condivisa` | |
| local config | `configurazione locale` | |
| key | `chiave` | API or encryption key; not `password` |
| keychain | `portachiavi` | |
| environment variable | `variabile di ambiente` | |
| grant | `autorizzazione` | Verb: `concedere` |
| revoke | `revocare` | Noun: `revoca` |
| confirmation | `conferma` | |
| overwrite | `sovrascrivere` | |
| password | `password` | Cognate; use `Same as English:` if standalone |
| encryption | `crittografia` | |
| dry run | `simulazione` | |
| pending check | `controllo in sospeso` | |
| run | `esecuzione` | |
| run ID | `ID esecuzione` | |
| record | `registrazione` | Distinct from log (`registro`) |
| lock | `blocco` | |
| timeout | `timeout` | Masculine; or `tempo limite` |
| exit code | `codice di uscita` | |
| input | `input` | Cognate; file: `file di input` |
| output | `output` | Cognate; file: `file di output` |
| regular file | `file regolare` | |
| stage | `preparare` | Temporary staging before atomic publish |
| publish | `pubblicare` | Final atomic move to destination |
| cache | `cache` | Feminine; cognate |
| prerequisite | `prerequisito` | |
| check | `controllo` | Verb: `controllare` |
| doctor report | `rapporto doctor` | Keep `doctor` untranslated |
| hint | `suggerimento` | Label: `suggerimento:` |
| warning | `avviso` | Label: `avviso[{{.Code}}]:` |
| error | `errore` | Label: `errore[{{.Code}}]:` |
| archive | `archivio` | |
| compression level | `livello di compressione` | |
| lossless | `senza perdita` | |
| container | `contenitore` | |
| stream | `flusso` | |
| track | `traccia` | Audio, video, or subtitle track |
| frame | `fotogramma` | Video frame; use `frame` for Zstd/FLAC frames |
| frame rate | `frequenza dei fotogrammi` | |
| sample rate | `frequenza di campionamento` | |
| subtitle | `sottotitolo` | Plural: `sottotitoli` |
| chapter | `capitolo` | |
| codec | `codec` | Masculine, invariant plural; cognate |
| encoder | `codificatore` | |
| decoder | `decodificatore` | |
| bitrate | `bitrate` | Masculine; cognate |
| preset | `preimpostazione` | Distinct from `predefinito` |
| filter | `filtro` | |
| transcode | `transcodificare` | |
| metadata | `metadati` | Always plural |
| attachment | `allegato` | |
| sidecar | `file associato` | Sibling subtitle or metadata file |
| transcript | `trascrizione` | |
| page | `pagina` | |
