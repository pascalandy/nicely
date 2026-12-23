# Brazilian Portuguese (`pt-BR`)

How should Nicely text be translated into Brazilian Portuguese?

This guide extends the shared rules in [README.md](README.md) for `pt-BR`.

## Register and address

Use `você`, the standard, direct, and polite register in Brazilian Portuguese software and command-line tools.
Prefer neutral, pronoun-free phrasing in errors and reports, and `você` imperatives in hints.

## Grammar and real examples

- **Command summary:** Infinitive phrase, capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Armazenar a chave de um serviço no chaveiro`
- **Flag summary:** Infinitive phrase or concise noun phrase, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Mostrar os efeitos planejados e as verificações pendentes sem executar`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Serviço da chave, como deepgram`
- **Hint:** Imperative sentence in `você` form, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Passe --force para substituir o arquivo ou escolha outro caminho de saída.`
- **Error:** Direct declarative statement with neutral agreement around placeholders, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `Nenhuma chave para {{.Service}} em {{.Variable}} ou no chaveiro.`
- **Dry-run result:** Conditional verb (`Armazenaria`, `Escreveria`) or planned action phrase, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `Armazenaria uma chave para {{.Service}} no chaveiro.`

## Typography

- **Quotes:** Use straight double quotes (`"valor"`) in CLI messages.
- **Spaces:** Put no space before `:`, `;`, `!`, or `?` (`Substituir o arquivo?`).
- **Colons:** Attach `:` directly to the preceding word (`erro[{{.Code}}]:`, `dica:`).
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`valor…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1.234,5` (dot grouping, comma decimal). Keep SI units `B`, `kB`, `MB`, `GB`, `TB` and `ms`, `s`, `min`, `h` after a space (`1,5 MB`). Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Write each heading in accented capitals, as `en.toml` does (`OPÇÕES GLOBAIS`, `EXECUÇÃO`, `ESTADO`, `ENTRADAS`).

## Confirmation

- `confirm.choices`: `[s/N]`
- `confirm.yes`: `s, sim`

ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR forms: `one`, `other`. Optional form: `many` (exact millions; may be omitted and falls back to `other`).

- `one` covers `0`, `1`, and decimals with integer part 0 or 1 (`0 arquivo`, `1 arquivo`, `1,5 arquivo`).
- `other` covers `2` and above (`2 arquivos`, `2,5 arquivos`).
- **Trap:** Never write `um arquivo` or drop `{{.Count}}` in `one`, because `one` also renders `0` and `1,5`.

## Terms

| English | `pt-BR` | Note |
|---|---|---|
| command | `comando` | |
| subcommand | `subcomando` | |
| flag | `opção` | Avoid literal `bandeira` |
| switch | `chave booleana` | Or `interruptor`; flag without a value |
| argument | `argumento` | |
| provider | `provedor` | |
| domain | `domínio` | |
| slug | `slug` | Masculine; Nicely machine identifier |
| manifest | `manifesto` | |
| bundled | `embutido` | As in `embutido no ncly` |
| skill | `habilidade` | Keep `ncly skill` untranslated |
| usage | `uso` | Heading: `USO` |
| default | `padrão` | Phrase: `por padrão` |
| config | `configuração` | |
| shared config | `configuração compartilhada` | |
| local config | `configuração local` | |
| key | `chave` | API or encryption key; not `senha` |
| keychain | `chaveiro` | |
| environment variable | `variável de ambiente` | |
| grant | `concessão` | Verb: `conceder` |
| revoke | `revogar` | Noun: `revogação` |
| confirmation | `confirmação` | |
| overwrite | `sobrescrever` | |
| password | `senha` | Distinct from `chave` |
| encryption | `criptografia` | Standard pt-BR term |
| dry run | `simulação` | |
| pending check | `verificação pendente` | |
| run | `execução` | |
| run ID | `ID da execução` | |
| record | `registro` | |
| lock | `bloqueio` | |
| timeout | `tempo limite` | |
| exit code | `código de saída` | |
| input | `entrada` | File: `arquivo de entrada` |
| output | `saída` | File: `arquivo de saída` |
| regular file | `arquivo regular` | Never European `ficheiro` |
| directory, folder | `diretório` | Never `pasta` |
| stage | `preparar` | Temporary staging before atomic publish |
| publish | `publicar` | Final atomic move to destination |
| cache | `cache` | Masculine; cognate |
| prerequisite | `pré-requisito` | |
| check | `verificação` | Verb: `verificar` |
| doctor report | `relatório do doctor` | Keep `doctor` untranslated |
| hint | `dica` | Label: `dica:` |
| warning | `aviso` | Label: `aviso[{{.Code}}]:` |
| error | `erro` | Label: `erro[{{.Code}}]:` |
| archive | `arquivo compactado` | Distinct from plain `arquivo` (file) |
| compression level | `nível de compressão` | |
| lossless | `sem perdas` | |
| container | `contêiner` | |
| stream | `fluxo` | |
| track | `faixa` | Audio, video, or subtitle track |
| frame | `quadro` | Video or Zstd/FLAC frame |
| frame rate | `taxa de quadros` | |
| sample rate | `taxa de amostragem` | |
| subtitle | `legenda` | |
| chapter | `capítulo` | |
| codec | `codec` | Masculine; cognate |
| encoder | `codificador` | |
| decoder | `decodificador` | |
| bitrate | `taxa de bits` | |
| preset | `predefinição` | Distinct from `padrão` |
| filter | `filtro` | |
| transcode | `transcodificar` | |
| metadata | `metadados` | Always plural |
| attachment | `anexo` | |
| sidecar | `arquivo auxiliar` | Sibling subtitle or metadata file |
| transcript | `transcrição` | |
| page | `página` | |

## Additional terms

These recurring terms were fixed during translation so `sdk`, `core`, and all providers stay consistent.

| English | `pt-BR` | Note |
|---|---|---|
| shorthand | `abreviação` | Single-letter flag alias such as `-g` |
| handler | `manipulador` | Go command handler in a provider |
| worker | `worker` | Masculine; embedded helper script |
| version probe | `sonda de versão` | Program version check command |
| completion | `autocompletar` | Shell completion scripts |
| batch | `lote` | Multi-item command execution |
| pipe | `pipe` | Masculine; standard input or output pipe |
| status | `estado` | Heading `ESTADO`; keep command `status` untranslated |
| pass / warn / fail | `ok` / `aviso` / `falha` | Short doctor and status report labels |
| symlink | `link simbólico` | Never European `ligação simbólica` |
| frontmatter | `frontmatter` | Masculine; YAML block in `SKILL.md` |
| dictionary | `dicionário` | Zstandard compression dictionary |
| benchmark | `benchmark` | Masculine; cognate |
| cross-reference | `referência cruzada` | PDF xref table |
| linearization | `linearização` | PDF fast web view layout |
| stamp | `carimbo` | PDF overlay or underlay source |
| flatten | `achatar` | PDF annotations or stored rotation |
| inline image | `imagem inline` | Distinct from `arquivo incorporado` (embedded file) |
| timeline | `linha do tempo` | Video editing timeline |
| clip | `clipe` | Video or image clip |
| layer | `camada` | Video or AVIF image layer |
| keyframe | `quadro-chave` | Video keyframe |
| pixel format | `formato de pixel` | Video or image pixel format |
| filtergraph | `grafo de filtros` | FFmpeg filter pipeline |
| mux / demux | `multiplexar` / `demuxar` | Keep `muxer` and `demuxer` |
| passthrough | `passagem direta` | Stream or metadata copy without re-encoding |
| tune | `ajuste` | Encoder content tune setting |
| queue | `fila` | HandBrake encode queue |
| refiner | `refinador` | Subliminal metadata refiner |
