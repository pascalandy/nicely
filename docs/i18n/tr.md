# Turkish (`tr`)

How should Nicely text be translated into Turkish?

This guide extends the shared rules in [README.md](README.md) for `tr`.

## Register and address

Use formal `siz`, the standard polite register in Turkish software and command-line tools.
Prefer neutral or passive phrasing in errors and status lines, and formal `siz` imperatives (`-ın`, `-in`, `-un`, `-ün`) in hints.

## Grammar and real examples

- **Command summary:** Third-person aorist verb (`-ar`, `-er`, `-ır`, `-ir`, `-r`), capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Bir hizmetin anahtarını anahtarlıkta saklar`
- **Flag summary:** Third-person aorist verb or concise noun phrase, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Çalıştırmadan planlanan etkileri ve bekleyen denetimleri gösterir`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Anahtarın hizmeti, örneğin deepgram`
- **Hint:** Formal `siz` imperative sentence, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Dosyayı değiştirmek için --force geçirin veya başka bir çıktı yolu seçin.`
- **Error:** Direct declarative statement with a Turkish head noun after any unknown placeholder, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `{{.Variable}} değişkeninde veya anahtarlıkta {{.Service}} hizmeti için anahtar yok.`
- **Dry-run result:** Future or conditional planned phrasing, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `{{.Service}} hizmeti için anahtarlıkta bir anahtar saklanır.`

## Typography

- **Quotes:** Use straight double quotes (`"değer"`) in CLI output.
- **Spaces:** Put no space before `:`, `;`, `!`, or `?` (`Mevcut dosya değiştirilsin mi?`).
- **Colons:** Attach `:` directly to the preceding word (`hata[{{.Code}}]:`, `ipucu:`).
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`değer…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1.234,5` (dot grouping, comma decimal). Keep SI size units (`B`, `kB`, `MB`, `GB`, `TB`) and `ms`, `sn`, `dk`, `sa` after a space (`1,5 MB`). Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Match `en.toml` capitalization and follow Turkish dotted and dotless I casing strictly. Uppercase `i` is `İ` and uppercase `ı` is `I` (`GİRDİLER`, `ÇIKTI`, `DURUM`, `BAŞLANGIÇ`, `ÖĞELER`).
- **Suffixes on placeholders:** Never attach Turkish case suffixes directly to `{{.Path}}`, `{{.Service}}`, or `{{.Domain}}`, because vowel harmony depends on the runtime value. Place a Turkish head noun after the placeholder and inflect that noun (`{{.Path}} dosyası`, `{{.Service}} hizmeti`).

## Confirmation

- `confirm.choices`: `[e/H]`
- `confirm.yes`: `e, evet`

`H` stands for `Hayır` (default No). ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR forms: `one`, `other`. Turkish has no `many` form.

- `one` covers exact `1` (`1 dosya`), and `other` covers `0`, decimals, and `2` or more (`0 dosya`, `1,5 dosya`, `2 dosya`).
- **Trap:** Turkish nouns immediately after a cardinal number stay singular (`2 dosya`, never `2 dosyalar`). Thus `one` and `other` often carry identical text (`{{.Count}} dosya`), while `CheckCatalogs` still requires both keys.

## Terms

| English | `tr` | Note |
|---|---|---|
| command | `komut` | |
| subcommand | `alt komut` | |
| flag | `seçenek` | Avoid `anahtar`, reserved for `key` |
| switch | `mantıksal seçenek` | Boolean flag without a value |
| argument | `argüman` | |
| provider | `sağlayıcı` | |
| domain | `alan` | Keep technical sense distinct from DNS |
| slug | `slug` | Nicely machine identifier |
| manifest | `manifest` | Not `bildirim`, which reads as a notification; write `manifest dosyası` before a suffix |
| bundled | `yerleşik` | As in `ncly ile yerleşik` |
| skill | `beceri` | Keep `ncly skill` untranslated |
| usage | `kullanım` | Heading: `KULLANIM` |
| default | `varsayılan` | |
| config | `yapılandırma` | |
| shared config | `paylaşılan yapılandırma` | |
| local config | `yerel yapılandırma` | |
| key | `anahtar` | API or encryption key; not `parola` |
| keychain | `anahtarlık` | |
| environment variable | `ortam değişkeni` | |
| grant | `yetki` | Verb: `yetki vermek` |
| revoke | `geri almak` | Noun: `yetkiyi geri alma` |
| confirmation | `onay` | |
| overwrite | `üzerine yazmak` | |
| password | `parola` | Distinct from `anahtar` and `şifreleme` |
| encryption | `şifreleme` | |
| dry run | `deneme çalıştırması` | |
| pending check | `bekleyen denetim` | |
| run | `çalıştırma` | |
| run ID | `çalıştırma kimliği` | |
| record | `kayıt` | |
| lock | `kilit` | |
| timeout | `zaman aşımı` | |
| exit code | `çıkış kodu` | |
| input | `girdi` | File: `girdi dosyası` |
| output | `çıktı` | File: `çıktı dosyası` |
| regular file | `normal dosya` | |
| stage | `hazırlamak` | Temporary staging before atomic publish |
| publish | `yayınlamak` | Final atomic move to destination |
| cache | `önbellek` | |
| prerequisite | `ön koşul` | |
| check | `denetim` | Verb: `denetlemek` |
| doctor report | `doctor raporu` | Keep `doctor` untranslated |
| hint | `ipucu` | Label: `ipucu:` |
| warning | `uyarı` | Label: `uyarı[{{.Code}}]:` |
| error | `hata` | Label: `hata[{{.Code}}]:` |
| archive | `arşiv` | |
| compression level | `sıkıştırma düzeyi` | |
| lossless | `kayıpsız` | |
| container | `kapsayıcı` | |
| stream | `akış` | |
| track | `parça` | Audio, video, or subtitle track |
| frame | `kare` | Video frame; use `çerçeve` for Zstd/FLAC frames |
| frame rate | `kare hızı` | |
| sample rate | `örnekleme hızı` | |
| subtitle | `altyazı` | |
| chapter | `bölüm` | |
| codec | `kodek` | |
| encoder | `kodlayıcı` | |
| decoder | `kod çözücü` | |
| bitrate | `bit hızı` | |
| preset | `ön ayar` | Distinct from `varsayılan` |
| filter | `filtre` | |
| transcode | `yeniden kodlamak` | |
| metadata | `üst veri` | |
| attachment | `ek` | Embedded file in PDF or container |
| sidecar | `eşlikçi dosya` | Sibling subtitle or metadata file |
| transcript | `döküm` | Speech-to-text transcript |
| page | `sayfa` | |

## Additional terms

These recurring decisions keep core, the SDK, and providers consistent.
Place `%` before percentages (`%50`).

| English | `tr` | Note |
|---|---|---|
| folder, directory | `dizin` | Distinct from numeric `indis` |
| index | `indis` | Numeric index; distinct from `dizin` |
| terminal | `terminal` | Standard Turkish CLI term |
| pipe | `pipe bağlantısı` | Shell pipe; `boru hattı` is a pipeline |
| handler | `işleyici` | Go command handler |
| worker | `yardımcı betik` | Embedded helper script |
| probe | `sürüm sorgusu` | Short: `sorgu` |
| shorthand | `kısa biçim` | Single-letter CLI flag |
| flag group | `seçenek grubu` | Mutually related CLI flags |
| bit flag | `bayrak` | Numeric or CPU bit flag; keep `seçenek` for CLI flags |
| component | `bileşen` | Doctor component |
| pass / warn / fail / pending | `geçti` / `uyarı` / `başarısız` / `bekliyor` | Status labels |
| frontmatter | `ön bilgi` | YAML frontmatter block |
| media | `medya` | Distinct from `ortam` for environment |
| segment | `kesit` | Distinct from `bölüm` for chapter |
| trim | `kesmek` | Time cut; distinct from `kırpmak` for spatial crop |
| crop | `kırpmak` | Spatial image or video crop |
| scale | `ölçeklemek` | Resize video or image |
| mux / muxer / demuxer | `çoklamak` / `çoklayıcı` / `ayırıcı` | Stream packaging |
| disposition | `akış niteliği` | FFmpeg stream disposition |
| timeline | `zaman çizelgesi` | Video edit timeline |
| specification (spec) | `tanım` | Declarative edit spec |
| layer | `katman` | Image or video composition layer |
| transition | `geçiş` | Clip transition |
| shader | `gölgelendirici` | Transition shader |
| tune | `ince ayar` | Encoder content tune |
| passthrough | `doğrudan aktarım` | Codec or metadata passthrough |
| playlist | `oynatma listesi` | Media playlist |
| refiner | `iyileştirici` | Subtitle metadata refiner |
| linearization | `doğrusallaştırma` | Fast web PDF layout |
| cross-reference | `çapraz başvuru` | PDF xref table |
| annotation | `ek açıklama` | PDF annotation |
| flatten | `düzleştirmek` | Flatten annotations or rotation |
| dictionary | `sözlük` | Zstandard compression dictionary |
| benchmark | `kıyaslama` | Performance benchmark |
