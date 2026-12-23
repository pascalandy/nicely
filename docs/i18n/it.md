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
- **Headings:** Write each heading in accented capitals, as `en.toml` does (`OPZIONI GLOBALI`, `ESECUZIONE`, `STATO`, `COMANDO`).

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
| manifest | `manifesto` | Always `manifesto` across catalogs |
| bundled | `integrato` | As in `integrato in ncly` |
| skill | `skill` | Distinct from `capacità` (capabilities) |
| usage | `utilizzo` | Heading: `UTILIZZO` |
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
| timeout | `timeout` | Masculine; always `timeout` across catalogs |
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

### Additional decided terms

| English | `it` | Note |
|---|---|---|
| handler | `gestore` | Go command handler |
| worker | `worker` | Masculine; embedded script |
| probe | `sonda` | Version probe command |
| shorthand | `forma breve` | Single-letter flag such as `-v` |
| flag group | `gruppo di opzioni` | Mutually constrained set of flags |
| batch | `lotto` | Multi-item operation |
| item | `elemento` | Entry in a batch or run |
| state folder | `cartella di stato` | XDG state directory |
| shell | `shell` | Feminine; command interpreter |
| pipe | `pipe` | Feminine; standard stream pipe |
| completion | `completamento` | Shell completion script |
| pass / warn / fail | `superato` / `avviso` / `fallito` | Doctor and status check labels |
| pending | `in sospeso` | Dry-run pending check label |
| enter | `invio` | Enter key in interactive forms |
| esc | `esc` | Kept via `Same as English:` on Italian keyboards |
| submit | `conferma` | Form key help paired with `invio` |
| reasoning effort | `livello di ragionamento` | Agent reasoning effort setting |
| refiner | `raffinatore` | Subliminal metadata refiner |
| muxer / demuxer | `muxer` / `demuxer` | Masculine; media stream packaging tools |
| filtergraph | `grafo di filtri` | FFmpeg filter chain or graph |
| bitstream filter | `filtro bitstream` | FFmpeg bitstream filter |
| time base | `base temporale` | Media timeline or stream time base |
| disposition | `disposizione` | FFmpeg stream disposition |
| tune | `regolazione` | HandBrake encoder or filter content tune |
| flatten | `consolidare` | Flatten PDF annotations, fields, or rotation |
| linearization | `linearizzazione` | Fast web view PDF structure |
| cross-reference | `riferimento incrociato` | PDF xref table entry |
| symlink | `collegamento simbolico` | Symbolic link path |
| hard link | `collegamento fisico` | Atomic publication hard link |
