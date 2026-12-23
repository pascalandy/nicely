# Spanish (`es`)

How should Nicely text be translated into Spanish?

This guide extends the shared rules in [README.md](README.md) for `es`.

## Register and address

Use neutral international Spanish with formal `usted`, avoiding regional `tú`, `vos`, and `vosotros` forms.
Prefer impersonal or nominal phrasing in errors and status lines, and `usted` imperatives in hints.

## Grammar and real examples

- **Command summary:** Infinitive phrase, capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Guardar la clave de un servicio en el llavero`
- **Flag summary:** Infinitive phrase or concise noun phrase, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Mostrar los efectos previstos y las comprobaciones pendientes sin ejecutar`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Servicio de la clave, como deepgram`
- **Hint:** Imperative sentence in `usted` form, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Pase --force para reemplazar el archivo o elija otra ruta de salida.`
- **Error:** Direct declarative statement with neutral agreement around placeholders, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `No hay ninguna clave para {{.Service}} en {{.Variable}} ni en el llavero.`
- **Dry-run result:** Conditional verb (`Guardaría`, `Escribiría`) or planned action phrase, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `Guardaría una clave para {{.Service}} en el llavero.`

## Typography

- **Quotes:** Use straight double quotes (`"valor"`) in CLI output for clean terminal legibility across regions.
- **Spaces:** Put no space before `:`, `;`, `!`, or `?`. Always include opening `¿` and `¡` in questions and exclamations (`¿Reemplazar el archivo?`).
- **Colons:** Attach `:` directly to the preceding word (`error[{{.Code}}]:`, `sugerencia:`).
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`valor…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1.234,5` (dot grouping, comma decimal). Keep SI units `B`, `kB`, `MB`, `GB`, `TB` and `ms`, `s`, `min`, `h` after a space (`1,5 MB`). Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Write each heading in accented capitals, as `en.toml` does (`OPCIONES GLOBALES`, `EJECUCIÓN`, `ESTADO`, `ENTRADAS`).

## Confirmation

- `confirm.choices`: `[s/N]`
- `confirm.yes`: `s, sí, si`

Both accented `sí` and unaccented `si` confirm, and ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR forms: `one`, `other`. Optional form: `many` (exact millions; may be omitted and falls back to `other`).

- `one` covers exact `1` (`1 archivo`).
- `other` covers `0`, decimals, and `2` or more (`0 archivos`, `1,5 archivos`, `2 archivos`).
- **Trap:** Keep `{{.Count}}` in `one` even though `CheckCatalogs` permits omitting it, so counts stay explicit.

## Terms

| English | `es` | Note |
|---|---|---|
| command | `comando` | |
| subcommand | `subcomando` | |
| flag | `opción` | Avoid literal `bandera` |
| switch | `interruptor` | Boolean flag without a value |
| argument | `argumento` | |
| provider | `proveedor` | |
| domain | `dominio` | |
| slug | `slug` | Masculine; Nicely machine identifier |
| manifest | `manifiesto` | |
| bundled | `integrado` | As in `integrado en ncly` |
| skill | `habilidad` | Keep `ncly skill` untranslated |
| usage | `uso` | Heading: `USO` |
| default | `predeterminado` | Phrase: `de forma predeterminada` |
| config | `configuración` | |
| shared config | `configuración compartida` | |
| local config | `configuración local` | |
| key | `clave` | API or encryption key; not `contraseña` |
| keychain | `llavero` | |
| environment variable | `variable de entorno` | |
| grant | `autorización` | Verb: `conceder` |
| revoke | `revocar` | Noun: `revocación` |
| confirmation | `confirmación` | |
| overwrite | `sobrescribir` | |
| password | `contraseña` | Distinct from `clave` |
| encryption | `cifrado` | Never `encriptación` |
| dry run | `simulación` | |
| pending check | `comprobación pendiente` | |
| run | `ejecución` | |
| run ID | `ID de ejecución` | |
| record | `registro` | Distinct from log (`registro de eventos`) |
| lock | `bloqueo` | |
| timeout | `tiempo límite` | |
| exit code | `código de salida` | |
| input | `entrada` | File: `archivo de entrada` |
| output | `salida` | File: `archivo de salida` |
| regular file | `archivo regular` | Avoid regional `fichero` |
| directory, folder | `directorio` | Never `carpeta`; the parent is `directorio padre` |
| stage | `preparar` | Temporary staging before atomic publish |
| publish | `publicar` | Final atomic write to destination |
| cache | `caché` | |
| prerequisite | `requisito previo` | |
| check | `comprobación` | Verb: `comprobar` |
| doctor report | `informe de doctor` | Keep `doctor` untranslated |
| hint | `sugerencia` | Label: `sugerencia:` |
| warning | `advertencia` | Label: `advertencia[{{.Code}}]:` |
| error | `error` | Label: `error[{{.Code}}]:`; cognate |
| archive | `archivo comprimido` | Distinct from plain `archivo` (file) |
| compression level | `nivel de compresión` | |
| lossless | `sin pérdida` | |
| container | `contenedor` | |
| stream | `flujo` | |
| track | `pista` | Audio, video, or subtitle track |
| frame | `fotograma` | Video frame; use `trama` for Zstd/FLAC frames |
| frame rate | `velocidad de fotogramas` | |
| sample rate | `frecuencia de muestreo` | |
| subtitle | `subtítulo` | |
| chapter | `capítulo` | |
| codec | `códec` | |
| encoder | `codificador` | |
| decoder | `decodificador` | |
| bitrate | `tasa de bits` | |
| preset | `preajuste` | Distinct from `predeterminado` |
| filter | `filtro` | |
| transcode | `transcodificar` | |
| metadata | `metadatos` | Always plural |
| attachment | `archivo adjunto` | Short: `adjunto` |
| sidecar | `archivo complementario` | Sibling subtitle or metadata file |
| transcript | `transcripción` | |
| page | `página` | |

## Additional terms

These decisions keep recurring terms consistent across core, the SDK, and providers.
Use `video` without accent, `agregar` for adding items, `anexar` for appending, `intro` for Enter, and `esc` for Escape.

| English | `es` | Note |
|---|---|---|
| array | `lista` | Avoid regional `arreglo` |
| batch | `lote` | |
| bitstream | `flujo de bits` | |
| channel layout | `disposición de canales` | |
| completion | `completado` | Shell completion scripts |
| crop | `recorte` | Verb: `recortar` |
| cross-reference | `referencia cruzada` | |
| deinterlace | `desentrelazar` | |
| demuxer | `demultiplexor` | |
| embedded file | `archivo incrustado` | |
| endpoint | `punto de conexión` | |
| filtergraph | `grafo de filtros` | |
| flatten | `acoplar` | PDF annotations, forms, and rotation |
| frontmatter | `frontmatter` | Kept in `SKILL.md` checks |
| handler | `controlador` | Command handler or device driver |
| hardware acceleration | `aceleración por hardware` | |
| headless | `sin interfaz gráfica` | Avoid literal `sin cabeza` |
| keyframe | `fotograma clave` | |
| linearize | `linealizar` | |
| mixdown | `mezcla de canales` | |
| mux | `multiplexar` | `muxer`: `multiplexor`; `remux`: `remultiplexar` |
| passthrough | `paso directo` | |
| pipe | `tubería` | |
| pixel format | `formato de píxeles` | |
| queue | `cola` | |
| refiner | `refinador` | Metadata refiner |
| sample format | `formato de muestras` | |
| shell | `shell` | Masculine (`el shell`) |
| shorthand | `abreviatura` | Single-letter flag shorthand |
| status labels | `bien`, `aviso`, `fallo` | Short labels for `pass`, `warn`, `fail` |
| symlink | `enlace simbólico` | |
| timecode | `código de tiempo` | |
| timeline | `línea de tiempo` | |
| timestamp | `marca de tiempo` | |
| tune | `ajuste de afinación` | Short: `ajuste` |
| worker | `script auxiliar` | Embedded provider helper script |
| wrapper | `lanzador` | Avoid `contenedor` (reserved for `container`) |
