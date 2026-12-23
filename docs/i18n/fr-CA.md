# Canadian French (`fr-CA`)

How should Nicely text be translated into Canadian French?

This guide extends the shared rules in [README.md](README.md) for `fr-CA`.

## Register and address

Use formal `vous` in Canadian French, because `vous` is the standard, respectful register for Quebec and Canadian CLI tools.
Prefer neutral, pronoun-free wording in errors and status lines, and use `vous` imperatives in hints and confirmations.

## Grammar and real examples

- **Command summary:** Infinitive phrase, capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Enregistrer la clé d'un service dans le trousseau`
- **Flag summary:** Infinitive phrase or concise noun phrase matching English, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Afficher les effets prévus et les vérifications en attente sans exécuter`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Service de la clé, comme deepgram`
- **Hint:** Imperative sentence in `vous` form, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Passez --force pour remplacer le fichier, ou choisissez un autre chemin de sortie.`
- **Error:** Direct declarative statement with neutral agreement around placeholders, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `Aucune clé pour {{.Service}} dans {{.Variable}} ni dans le trousseau.`
- **Dry-run result:** Conditional verb (`Enregistrerait`, `Écrirait`) or planned noun phrase, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `Enregistrerait une clé pour {{.Service}} dans le trousseau.`

## Typography

- **Quotes:** Use French guillemets with non-breaking spaces (`U+00A0`: `« valeur »`). Keep straight ASCII quotes only inside literal command syntax.
- **Spaces:** Put a non-breaking space (`U+00A0`) before `:` (`erreur[{{.Code}}] :`, `conseil :`). Put no space before `;`, `!`, or `?` (`Remplacer le fichier?`).
- **Colons:** Follow Canadian French spacing (`label : valeur`) in prose and labels; keep `:` unspaced inside literal URLs, timestamps, or key syntax.
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`mot…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1 234,5` (`U+00A0` grouping, comma decimal). Use `o`, `ko`, `Mo`, `Go`, `To` and `ms`, `s`, `min`, `h` after `U+00A0` (`1,5 Mo`). Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Match `en.toml` capitalization: sentence case where English uses sentence case (`Options globales`), and accented all capitals where English uses all capitals (`EXÉCUTION`, `ÉTAT`, `ENTRÉES`).

## Confirmation

- `confirm.choices`: `[o/N]`
- `confirm.yes`: `o, oui`

ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR forms: `one`, `other`. Optional form: `many` (exact millions; may be omitted and falls back to `other`).

- `one` covers `0`, `1`, and decimals with integer part 0 or 1 (`0 fichier`, `1 fichier`, `1,5 fichier`).
- `other` covers `2` and above (`2 fichiers`, `2,5 fichiers`).
- **Trap:** Never write `un fichier` or omit `{{.Count}}` in `one`, because `one` also renders `0` and `1,5`.

## Terms

| English | `fr-CA` | Note |
|---|---|---|
| command | `commande` | |
| subcommand | `sous-commande` | |
| flag | `option` | Avoid `drapeau` in user-facing text |
| switch | `commutateur` | Boolean flag without a value |
| argument | `argument` | Cognate; use `Same as English:` if standalone |
| provider | `provider` | Kept masculine per D012 until changed |
| domain | `domaine` | |
| slug | `slug` | Masculine; Nicely machine identifier |
| manifest | `manifeste` | |
| bundled | `intégré` | As in `intégré à ncly` |
| skill | `compétence` | Keep `ncly skill` untranslated |
| usage | `utilisation` | Heading: `Utilisation` |
| default | `par défaut` | Noun: `valeur par défaut` |
| config | `configuration` | |
| shared config | `configuration partagée` | |
| local config | `configuration locale` | |
| key | `clé` | API or encryption key; not `mot de passe` |
| keychain | `trousseau` | Standard Canadian French OS term |
| environment variable | `variable d'environnement` | |
| grant | `autorisation` | Verb: `accorder`; avoid `octroi` |
| revoke | `révoquer` | Noun: `révocation` |
| confirmation | `confirmation` | Cognate; use `Same as English:` if standalone |
| overwrite | `écraser` | Use `remplacer` when English says `replace` |
| password | `mot de passe` | Distinct from `clé` |
| encryption | `chiffrement` | Never `cryptage` |
| dry run | `simulation` | Avoid `exécution à blanc` |
| pending check | `vérification en attente` | |
| run | `exécution` | Distinct from `enregistrement` |
| run ID | `identifiant d'exécution` | |
| record | `enregistrement` | Avoid `journal`, reserved for logs |
| lock | `verrou` | |
| timeout | `délai maximal` | Verb form: `délai dépassé` |
| exit code | `code de sortie` | |
| input | `entrée` | File: `fichier d'entrée` |
| output | `sortie` | File: `fichier de sortie` |
| regular file | `fichier ordinaire` | POSIX term; not a directory or symlink |
| stage | `préparer` | Atomic temporary staging before publish |
| publish | `publier` | Final atomic move to destination |
| cache | `cache` | Masculine; cognate |
| prerequisite | `prérequis` | Invariant plural |
| check | `vérification` | Verb: `vérifier` |
| doctor report | `rapport doctor` | Keep `doctor` untranslated |
| hint | `conseil` | Label: `conseil :`; avoid `indice` |
| warning | `avertissement` | Label: `avertissement[{{.Code}}] :` |
| error | `erreur` | Label: `erreur[{{.Code}}] :` |
| archive | `archive` | Feminine; cognate |
| compression level | `niveau de compression` | |
| lossless | `sans perte` | |
| container | `conteneur` | |
| stream | `flux` | Invariant plural |
| track | `piste` | Audio, video, or subtitle track |
| frame | `image` | Video frame; use `trame` for Zstd/FLAC frames |
| frame rate | `fréquence d'images` | |
| sample rate | `fréquence d'échantillonnage` | |
| subtitle | `sous-titre` | Plural: `sous-titres` |
| chapter | `chapitre` | |
| codec | `codec` | Masculine; cognate |
| encoder | `encodeur` | |
| decoder | `décodeur` | |
| bitrate | `débit binaire` | Short: `débit` |
| preset | `préréglage` | Distinct from `valeur par défaut` |
| filter | `filtre` | |
| transcode | `transcoder` | |
| metadata | `métadonnées` | Always plural in French |
| attachment | `pièce jointe` | Embedded file in PDF or container |
| sidecar | `fichier compagnon` | Sibling subtitle or metadata file |
| transcript | `transcription` | Avoid `transcript`, a school record in fr-CA |
| page | `page` | Feminine; cognate |
| shorthand | `forme courte` | Short option such as `-g` |
| handler | `gestionnaire` | Go handler for a command |
| worker | `exécutant` | Embedded provider script |
| pass | `réussi` | Doctor and status check label |
| warn | `avert.` | Compact status check label |
| fail | `échec` | Status check and auth status label |
| pending | `en attente` | Dry-run pending check label |
| frontmatter | `en-tête YAML` | YAML header of `SKILL.md` |
| cookie | `témoin` | Browser cookie, OQLF term |
| batch | `lot` | Group of items in one call |
| symlink | `lien symbolique` | Symbolic link |
| logfile | `fichier journal` | Distinct from `record` (`enregistrement`) |
| dictionary | `dictionnaire` | Zstandard dictionary; verb `entraîner` |
| benchmark | `test de performance` | Zstandard benchmark |
| dots per inch | `points par pouce` | DPI in Ghostscript |
| layer | `couche` | AVIF and Editly layers |
| clip | `clip` | Editly video, image, or title clip |
| shader | `shader` | Editly transition shader |
| subtitle provider | `fournisseur de sous-titres` | External service, distinct from Nicely `provider` |
| refiner | `affineur` | Subliminal metadata refiner; verb `affiner` |
| directory, folder | `dossier` | Avoid `répertoire` |
| thread | `fil d'exécution` | Never bare `fil` |
| inline (PDF data) | `intégré au flux` | Never `en ligne`, which means online |
| unknown count | `trames : 3` | Avoid `trame(s)` |
