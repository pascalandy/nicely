# Russian (`ru`)

How should Nicely text be translated into Russian?

This guide extends the shared rules in [README.md](README.md) for `ru`.

## Register and address

Use formal `вы` in lowercase, which is the standard polite register in Russian software and CLI tools.
Never capitalize `Вы` in catalog entries.
Prefer neutral, impersonal phrasing in errors and reports, and lowercase `вы` imperatives in hints.

## Grammar and real examples

- **Command summary:** Infinitive phrase, capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Сохранить ключ сервиса в связке ключей`
- **Flag summary:** Infinitive phrase or concise noun phrase, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Показать планируемые изменения и отложенные проверки без запуска`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Сервис ключа, например deepgram`
- **Hint:** Imperative sentence in lowercase `вы` form, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Передайте --force, чтобы заменить файл, или укажите другой путь вывода.`
- **Error:** Direct declarative statement with a declined Russian head noun before each placeholder, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `Ключ для сервиса {{.Service}} не найден в переменной {{.Variable}} и связке ключей.`
- **Dry-run result:** Future-planned phrasing (`Будет...` or `Планируется...`), ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `Ключ для сервиса {{.Service}} будет сохранён в связке ключей.`

## Typography

- **Quotes:** Use Russian guillemets without inner spaces (`«значение»`) in prose. Use straight ASCII quotes only inside literal command syntax.
- **Spaces:** Put no space before `:`, `;`, `!`, or `?` (`Заменить существующий файл?`).
- **Colons:** Attach `:` directly to the preceding word (`ошибка[{{.Code}}]:`, `подсказка:`).
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`значение…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1 234,5` (`U+00A0` grouping, comma decimal). Use `Б`, `КБ`, `МБ`, `ГБ`, `ТБ` and `мс`, `с`, `мин`, `ч` after `U+00A0` (`1,5 МБ`). Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Write each heading in capitals, as `en.toml` does (`ГЛОБАЛЬНЫЕ ФЛАГИ`, `ЗАПУСК`, `СТАТУС`, `ВХОДНЫЕ ДАННЫЕ`).
- **Case agreement around placeholders:** Russian declines nouns across six cases. Never rely on the grammatical gender or case of an unknown `{{.Path}}`, `{{.Service}}`, or `{{.Domain}}`. Place a Russian head noun before the placeholder and decline that noun (`файл {{.Path}}`, `сервис {{.Service}}`, `провайдер {{.Domain}}`).

## Confirmation

- `confirm.choices`: `[д/Н]`
- `confirm.yes`: `д, да`

`Н` stands for `Нет` (default No). ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR forms: `one`, `few`, `many`, `other`. Every plural entry in `ru.toml` must supply all four forms.

- `one`: integers ending in `1` except `11` (`1`, `21`, `31`, `101`); nominative singular (`{{.Count}} файл`).
- `few`: integers ending in `2`, `3`, `4` except `12`, `13`, `14` (`2`, `3`, `4`, `22`); genitive singular (`{{.Count}} файла`).
- `many`: `0`, teens `11` to `14`, and integers ending in `5` to `9` or `0` (`0`, `5`, `11`, `20`); genitive plural (`{{.Count}} файлов`).
- `other`: decimal and fractional numbers (`0,5`, `1,5`, `2,5`); genitive singular (`{{.Count}} файла`, `{{.N}} МБ`).
- **Traps:** `one` covers `21`, `31`, and `101`, so never omit `{{.Count}}` or write `один` in `one`. Never put genitive plural in `other` for fractional counts.

## Terms

| English | `ru` | Note |
|---|---|---|
| command | `команда` | |
| subcommand | `подкоманда` | |
| flag | `флаг` | |
| switch | `переключатель` | Boolean flag without a value |
| argument | `аргумент` | |
| provider | `провайдер` | |
| domain | `домен` | |
| slug | `слаг` | Nicely machine identifier |
| manifest | `манифест` | |
| bundled | `встроенный` | As in `встроен в ncly` |
| skill | `навык` | Keep `ncly skill` untranslated |
| usage | `использование` | Heading: `ИСПОЛЬЗОВАНИЕ` |
| default | `по умолчанию` | Noun: `значение по умолчанию` |
| config | `конфигурация` | |
| shared config | `общая конфигурация` | |
| local config | `локальная конфигурация` | |
| key | `ключ` | API or encryption key; not `пароль` |
| keychain | `связка ключей` | Standard OS keychain term |
| environment variable | `переменная окружения` | |
| grant | `разрешение` | Verb: `выдать доступ` or `предоставить ключ` |
| revoke | `отозвать` | Noun: `отзыв` |
| confirmation | `подтверждение` | |
| overwrite | `перезаписать` | |
| password | `пароль` | Distinct from `ключ` |
| encryption | `шифрование` | |
| dry run | `пробный запуск` | |
| pending check | `отложенная проверка` | |
| run | `запуск` | |
| run ID | `идентификатор запуска` | Short: `ID запуска` |
| record | `запись` | Distinct from log (`журнал`) |
| lock | `блокировка` | |
| timeout | `тайм-аут` | Or `лимит времени`; stay consistent |
| exit code | `код выхода` | |
| input | `вход` | File: `входной файл` |
| output | `вывод` | File: `выходной файл` |
| regular file | `обычный файл` | POSIX term; not a directory or symlink |
| stage | `подготовить` | Temporary staging before atomic publish |
| publish | `опубликовать` | Final atomic move to destination |
| cache | `кэш` | Prefer `кэш` over `кеш` everywhere |
| prerequisite | `предварительное требование` | Short: `требование` |
| check | `проверка` | Verb: `проверить` |
| doctor report | `отчёт doctor` | Keep `doctor` untranslated |
| hint | `подсказка` | Label: `подсказка:` |
| warning | `предупреждение` | Label: `предупреждение[{{.Code}}]:` |
| error | `ошибка` | Label: `ошибка[{{.Code}}]:` |
| archive | `архив` | |
| compression level | `уровень сжатия` | |
| lossless | `без потерь` | |
| container | `контейнер` | |
| stream | `поток` | |
| track | `дорожка` | Audio, video, or subtitle track |
| frame | `кадр` | Video frame; use `фрейм` for Zstd/FLAC frames |
| frame rate | `частота кадров` | |
| sample rate | `частота дискретизации` | |
| subtitle | `субтитр` | Plural: `субтитры` |
| chapter | `глава` | |
| codec | `кодек` | |
| encoder | `кодировщик` | |
| decoder | `декодер` | |
| bitrate | `битрейт` | |
| preset | `пресет` | Distinct from `по умолчанию` |
| filter | `фильтр` | |
| transcode | `перекодировать` | |
| metadata | `метаданные` | Always plural |
| attachment | `вложение` | Embedded file in PDF or container |
| sidecar | `сопутствующий файл` | Sibling subtitle or metadata file |
| transcript | `расшифровка` | Speech-to-text transcript |
| page | `страница` | |
| effects | `воздействие` | Side effects listed in `--help` |
| pass / warn / fail | `успех` / `внимание` / `сбой` | Status labels in `doctor` |
| pending | `ожидает` | Dry-run status label |
| worker | `встроенный скрипт` | Embedded helper script |
| reasoning effort | `уровень рассуждения` | Agent reasoning level |
| muxer / demuxer | `мультиплексор` / `демультиплексор` | Container stream muxing |
| bitstream filter | `фильтр битового потока` | FFmpeg `bsf` |
| filtergraph | `граф фильтров` | FFmpeg filter pipeline |
| pixel format | `формат пикселей` | Video pixel format |
| channel layout | `схема аудиоканалов` | Audio channel layout |
| disposition | `назначение потока` | Stream role (default, forced) |
| timeline | `таймлайн` | Editing timeline |
| clip | `клип` | Media segment |
| title | `раздел` | Disc title; distinct from `глава` |
| passthrough | `сквозное копирование` | Stream copy without re-encoding |
| refiner | `уточнитель метаданных` | Metadata refiner |
| linearization | `линеаризация` | Fast web view PDF layout |
| cross-reference | `перекрёстная ссылка` | PDF xref table |
| annotation | `аннотация` | PDF annotation |
| dictionary | `словарь` | Zstd dictionary |
| render | `рендерить` | Produce output media |
