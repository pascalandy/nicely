# Indonesian (`id`)

How should Nicely text be translated into Indonesian?

This guide extends the shared rules in [README.md](README.md) for `id`.

## Register and address

Use formal `Anda`, the standard polite register in Indonesian technical tools and documentation.
Prefer pronoun-free phrasing in errors and reports, and direct polite imperatives in hints.

## Grammar and real examples

- **Command summary:** Active `me-` verb phrase, capitalized first word, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `Menyimpan kunci layanan di gantungan kunci`
- **Flag summary:** Active `me-` verb phrase or concise noun phrase, no trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `Menampilkan efek terencana dan pemeriksaan tertunda tanpa menjalankan`
- **Argument summary:** Noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `Layanan kunci, seperti deepgram`
- **Hint:** Direct polite imperative sentence, ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `Berikan --force untuk mengganti berkas, atau pilih jalur keluaran lain.`
- **Error:** Direct declarative statement with neutral wording around placeholders, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `Tidak ada kunci untuk {{.Service}} di {{.Variable}} atau gantungan kunci.`
- **Dry-run result:** `Akan` + verb phrase describing the planned action, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `Akan menyimpan kunci untuk {{.Service}} di gantungan kunci.`

## Typography

- **Quotes:** Use straight double quotes (`"nilai"`) in CLI output.
- **Spaces:** Put no space before `:`, `;`, `!`, or `?` (`Ganti berkas yang ada?`).
- **Colons:** Attach `:` directly to the preceding word (`galat[{{.Code}}]:`, `petunjuk:`).
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`nilai…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1.234,5` (dot grouping, comma decimal). Keep SI units `B`, `kB`, `MB`, `GB`, `TB` and `ms`, `s`, `min`, `h` after a space (`1,5 MB`). Keep ISO 8601 dates (`2026-10-06`). Keep ASCII decimal dots in literal CLI flag examples (`0.01`, `1.0`, `44.1kHz`) because Go flag parsers expect `.`.
- **Headings:** Write each heading in capitals, as `en.toml` does (`OPSI GLOBAL`, `EKSEKUSI`, `STATUS`, `MASUKAN`).

## Confirmation

- `confirm.choices`: `[y/T]`
- `confirm.yes`: `y, ya`

`T` stands for `Tidak` (default No). ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR form: `other` only. `CheckCatalogs` refuses `one`, `few`, `many`, and other plural keys.

- Indonesian nouns do not inflect after a number (`0 berkas`, `1 berkas`, `2 berkas`).
- **Trap:** Never use noun reduplication (`berkas-berkas`) directly after `{{.Count}}`.

## Terms

| English | `id` | Note |
|---|---|---|
| command | `perintah` | |
| subcommand | `subperintah` | |
| flag | `opsi` | |
| switch | `sakelar` | Boolean flag without a value |
| argument | `argumen` | |
| provider | `penyedia` | |
| domain | `domain` | Cognate; use `Same as English:` if standalone |
| slug | `slug` | Nicely machine identifier |
| manifest | `manifes` | |
| bundled | `disertakan` | As in `disertakan dalam ncly`; distinct from `bawaan` |
| skill | `keterampilan` | Keep `ncly skill` untranslated |
| usage | `penggunaan` | Heading: `PENGGUNAAN` |
| default | `bawaan` | Phrase: `secara bawaan` |
| config | `konfigurasi` | |
| shared config | `konfigurasi bersama` | |
| local config | `konfigurasi lokal` | |
| key | `kunci` | API or encryption key; distinct from `pengunci` |
| keychain | `gantungan kunci` | Standard OS keychain term |
| environment variable | `variabel lingkungan` | |
| grant | `izin` | Verb: `berikan izin` |
| revoke | `cabut` | Noun: `pencabutan` |
| confirmation | `konfirmasi` | |
| overwrite | `timpa` | Verb: `menimpa` |
| password | `kata sandi` | Distinct from `kunci` |
| encryption | `enkripsi` | |
| dry run | `simulasi` | Avoid `uji coba`, which sounds like testing |
| pending check | `pemeriksaan tertunda` | |
| run | `eksekusi` | |
| run ID | `ID eksekusi` | |
| record | `catatan` | Distinct from log (`log`) |
| lock | `pengunci` | Avoid bare `kunci`, reserved for `key` |
| timeout | `batas waktu` | |
| exit code | `kode keluar` | |
| input | `masukan` | File: `berkas masukan` |
| output | `keluaran` | File: `berkas keluaran` |
| regular file | `berkas biasa` | Not a directory or symlink |
| stage | `siapkan` | Temporary staging before atomic publish |
| publish | `terbitkan` | Final atomic move to destination |
| cache | `cache` | Avoid `singgahan`, which readers do not recognize |
| prerequisite | `prasyarat` | |
| check | `pemeriksaan` | Verb: `periksa` |
| doctor report | `laporan doctor` | Keep `doctor` untranslated |
| hint | `petunjuk` | Label: `petunjuk:` |
| warning | `peringatan` | Label: `peringatan[{{.Code}}]:` |
| error | `galat` | Label: `galat[{{.Code}}]:` |
| archive | `arsip` | |
| compression level | `tingkat kompresi` | |
| lossless | `tanpa kehilangan` | |
| container | `wadah` | |
| stream | `aliran` | |
| track | `trek` | Audio, video, or subtitle track |
| frame | `bingkai` | Video or Zstd/FLAC frame |
| frame rate | `laju bingkai` | |
| sample rate | `laju sampel` | |
| subtitle | `takarir` | Official KBBI term; avoid mixing `subtitel` |
| chapter | `bab` | |
| codec | `kodek` | |
| encoder | `enkoder` | |
| decoder | `dekoder` | |
| bitrate | `laju bit` | |
| preset | `prasetel` | Distinct from `bawaan` |
| filter | `filter` | Cognate; use `Same as English:` if standalone |
| transcode | `transkode` | Verb: `mentranskode` |
| metadata | `metadata` | Cognate; use `Same as English:` if standalone |
| attachment | `lampiran` | |
| sidecar | `berkas pendamping` | Sibling subtitle or metadata file |
| transcript | `transkrip` | |
| page | `halaman` | |
| file | `berkas` | Distinct from `direktori` |
| directory, folder | `direktori` | Avoid `folder` |
| path | `jalur` | Keep `PATH` untranslated as env variable |
| service | `layanan` | |
| executable | `berkas eksekusi` | Distinct from `eksekusi` (`run`) |
| handler | `penangan` | |
| worker | `pekerja` | |
| pipe | `pipa` | |
| shell | `shell` | `completion`: `pelengkapan` |
| item | `item` | Cognate |
| status | `status` | Cognate; use `Same as English:` if standalone |
| model | `model` | Cognate; use `Same as English:` if standalone |
| pass / warn / fail | `lulus` / `peringatan` / `gagal` | Doctor check results |
| setting | `pengaturan` | Distinct from `konfigurasi` (`config`) |
| encode / decode | `enkode` / `dekode` | Verbs: `mengenkode`, `mendekode`; media nouns: `enkoding`, `dekoding`; text encoding: `pengodean` |
| compress / decompress | `kompres` / `dekompresi` | Verbs: `mengompres`, `mendekompresi`; noun: `kompresi` |
| byte | `bita` | |
| pixel | `piksel` | |
| channel | `kanal` | |
| header | `header` | Technical term |
| font | `font` | Avoid `fon` |
| browser | `peramban` | |
| cookie | `kuki` | |
| symlink | `tautan simbolis` | |
| playlist | `daftar putar` | |
| timeline | `lini masa` | |
| queue | `antrean` | KBBI spelling; avoid `antrian` |
| keyframe | `bingkai kunci` | |
| filtergraph | `grafik filter` | |
| driver | `driver` | Hardware or video driver |
| clip | `klip` | |
| layer | `lapisan` | |
| transition | `transisi` | |
| crop | `pemangkasan` | Verb: `memangkas` |
| embedded file | `berkas tertanam` | Distinct from `lampiran` (`attachment`) |
| linearization | `linearisasi` | PDF fast web view |
| cross-reference | `referensi silang` | PDF xref table |
| frontmatter | `frontmatter` | Markdown YAML metadata block |
