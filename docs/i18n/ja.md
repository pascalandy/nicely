# Japanese (`ja`)

How should Nicely text be translated into Japanese?

This guide extends the shared rules in [README.md](README.md) for `ja`.

## Register and address

Use polite `です・ます` style for all full sentences, avoiding second-person pronouns such as `あなた`.
Use concise dictionary form (`する`) or nominal endings in compact command, flag, and argument summaries so help tables stay scannable.

## Grammar and real examples

- **Command summary:** Dictionary-form verb phrase without a trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `サービスのキーをキーチェーンに保存する`
- **Flag summary:** Dictionary-form verb phrase or concise noun phrase without a trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `実行せずに予定された影響と保留中のチェックを表示する`
- **Argument summary:** Concise noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `キーのサービス名 (例: deepgram)`
- **Hint:** Polite `〜してください。` request ending with `。` unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `ファイルを置き換えるには --force を指定するか、別の出力パスを選択してください。`
- **Error:** Polite `です・ます` declarative sentence with neutral wording around placeholders, ending with `。`.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `{{.Variable}} およびキーチェーンに {{.Service}} のキーが見つかりません。`
- **Dry-run result:** Polite `〜する予定です。` planned phrasing so previews stay distinct from executed actions.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `{{.Service}} のキーをキーチェーンに保存する予定です。`

## Typography

- **Quotes:** Use Japanese corner brackets (`「値」`) in prose. Use straight ASCII quotes only inside literal command syntax.
- **Spaces:** Put no space between Japanese characters. Put one halfwidth space around CLI flags, paths, and placeholders inside Japanese text (`--force を指定`).
- **Colons:** Use halfwidth `:` followed by a space in labels (`エラー[{{.Code}}]:`, `ヒント:`) and after ASCII identifiers.
- **Ellipsis:** Use `…` (`U+2026`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1,234.5` (comma grouping, dot decimal). Keep SI size units (`B`, `kB`, `MB`, `GB`, `TB`) with a space (`1.5 MB`) and use `ms`, `秒`, `分`, `時間` for durations. Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Japanese has no letter case. Write concise noun headings matching English structure (`使い方`, `コマンド`, `グローバルフラグ`, `実行`, `ステータス`, `入力`).

## Confirmation

- `confirm.choices`: `[y/N]` (add `description = "Same as English: ASCII confirmation prompt avoids IME switching"`)
- `confirm.yes`: `はい`

Keeping `[y/N]` avoids IME switching on Japanese keyboards. ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR form: `other` only. `CheckCatalogs` refuses `one`, `few`, `many`, and other plural keys.

- Attach the natural Japanese counter directly after `{{.Count}}` (`{{.Count}}件`, `{{.Count}}ページ`, `{{.Count}}フレーム`, `{{.Count}}個のファイル`).
- **Trap:** Avoid English-style singular/plural phrasing; keep one natural sentence that works for `0`, `1`, and higher counts.

## Terms

| English | `ja` | Note |
|---|---|---|
| command | `コマンド` | |
| subcommand | `サブコマンド` | |
| flag | `フラグ` | |
| switch | `スイッチ` | Boolean flag without a value |
| argument | `引数` | |
| provider | `プロバイダー` | Keep long vowel `ー` consistent |
| domain | `ドメイン` | |
| slug | `スラッグ` | Nicely machine identifier |
| manifest | `マニフェスト` | |
| bundled | `同梱` | As in `ncly に同梱` |
| skill | `スキル` | Keep `ncly skill` untranslated |
| usage | `使い方` | Heading: `使い方` |
| default | `デフォルト` | |
| config | `設定` | |
| shared config | `共有設定` | |
| local config | `ローカル設定` | |
| key | `キー` | API or encryption key; not `パスワード` |
| keychain | `キーチェーン` | Standard OS keychain term |
| environment variable | `環境変数` | |
| grant | `許可` | Verb: `付与する` or `許可する` |
| revoke | `取り消す` | Noun: `取り消し` |
| confirmation | `確認` | |
| overwrite | `上書き` | Verb: `上書きする` |
| password | `パスワード` | Distinct from `キー` |
| encryption | `暗号化` | |
| dry run | `ドライラン` | |
| pending check | `保留中のチェック` | |
| run | `実行` | |
| run ID | `実行 ID` | Halfwidth space before `ID` |
| record | `記録` | Distinct from log (`ログ`) |
| lock | `ロック` | |
| timeout | `タイムアウト` | |
| exit code | `終了コード` | |
| input | `入力` | File: `入力ファイル` |
| output | `出力` | File: `出力ファイル` |
| regular file | `通常ファイル` | POSIX term; not a directory or symlink |
| stage | `ステージング` | Verb: `一時配置する` before atomic publish |
| publish | `公開` | Final atomic move to destination |
| cache | `キャッシュ` | |
| prerequisite | `前提条件` | |
| check | `チェック` | |
| doctor report | `doctor レポート` | Keep `doctor` untranslated |
| hint | `ヒント` | Label: `ヒント:` |
| warning | `警告` | Label: `警告[{{.Code}}]:` |
| error | `エラー` | Label: `エラー[{{.Code}}]:` |
| archive | `アーカイブ` | |
| compression level | `圧縮レベル` | |
| lossless | `可逆` | Or `ロスレス` for audio/video |
| container | `コンテナ` | |
| stream | `ストリーム` | |
| track | `トラック` | Audio, video, or subtitle track |
| frame | `フレーム` | Video or Zstd/FLAC frame |
| frame rate | `フレームレート` | |
| sample rate | `サンプリングレート` | |
| subtitle | `字幕` | |
| chapter | `チャプター` | |
| codec | `コーデック` | |
| encoder | `エンコーダー` | Keep long vowel `ー` consistent |
| decoder | `デコーダー` | Keep long vowel `ー` consistent |
| bitrate | `ビットレート` | |
| preset | `プリセット` | Distinct from `デフォルト` |
| filter | `フィルター` | Keep long vowel `ー` consistent |
| transcode | `トランスコード` | Verb: `トランスコードする` |
| metadata | `メタデータ` | |
| attachment | `添付ファイル` | |
| sidecar | `サイドカーファイル` | Sibling subtitle or metadata file |
| transcript | `文字起こし` | Speech-to-text transcript |
| page | `ページ` | |

## Additional terms

These recurring terms were fixed during translation so core, SDK, and providers stay consistent.

| English | `ja` | Note |
|---|---|---|
| pass | `正常` | Report status label; matches width of `警告` and `失敗` |
| fail | `失敗` | Report status label |
| pending | `保留` | Dry-run pending check label |
| worker | `ワーカー` | Embedded script or background process |
| folder | `フォルダー` | Keep long vowel `ー` consistent; distinct from `directory` |
| directory | `ディレクトリ` | Used when English writes `directory` |
| frontmatter | `フロントマター` | YAML metadata block in `SKILL.md` |
| reasoning effort | `推論レベル` | Agent reasoning effort setting |
| document | `文書` | PDF, PostScript, or JSON document |
| decompress | `展開` | Verb: `展開する` |
| encode | `エンコード` | Verb: `エンコードする` |
| decode | `デコード` | Verb: `デコードする` |
| mux | `多重化` | Verb: `多重化する`; `muxer` = `マクサー`, `demuxer` = `デマクサー` |
| filtergraph | `フィルターグラフ` | |
| bitstream filter | `ビットストリームフィルター` | |
| pixel format | `ピクセルフォーマット` | |
| sample format | `サンプルフォーマット` | |
| channel layout | `チャンネルレイアウト` | |
| keyframe | `キーフレーム` | |
| passthrough | `パススルー` | |
| deinterlace | `インターレース解除` | |
| hardware acceleration | `ハードウェアアクセラレーション` | |
| linearization | `リニアライズ` | PDF progressive web viewing |
| cross-reference | `相互参照` | PDF xref table or stream |
| refiner | `メタデータ補完ツール` | Subliminal metadata refiner |
