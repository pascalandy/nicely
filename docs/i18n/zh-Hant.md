# Traditional Chinese (`zh-Hant`)

How should Nicely text be translated into Traditional Chinese?

This guide extends the shared rules in [README.md](README.md) for `zh-Hant`.

## Register and address

Use neutral, concise technical Traditional Chinese following Taiwan usage, omitting personal pronouns whenever possible.
Use polite `您` only when a sentence must directly address the user.

## Grammar and real examples

- **Command summary:** Concise verb-object phrase without a trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `將服務金鑰儲存至鑰匙圈`
- **Flag summary:** Concise verb-object phrase or noun phrase without a trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `顯示預計效果與待執行檢查但不實際執行`
- **Argument summary:** Concise noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `金鑰所屬服務，例如 deepgram`
- **Hint:** Direct action sentence ending with a fullwidth period (`。`) unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `傳入 --force 以取代檔案，或選擇其他輸出路徑。`
- **Error:** Direct declarative sentence with neutral wording around placeholders, ending with `。`.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `在 {{.Variable}} 與鑰匙圈中皆找不到 {{.Service}} 的金鑰。`
- **Dry-run result:** `將` + planned action phrase, ending with `。`.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `將在鑰匙圈中儲存 {{.Service}} 的金鑰。`

## Typography

- **Quotes:** Use Traditional Chinese corner brackets (`「值」`) in prose. Use straight ASCII quotes only inside literal command syntax.
- **Spaces:** Put one halfwidth space between Chinese characters and Latin letters, digits, flags, or placeholders (`傳入 --force 以取代`). Put no space around fullwidth punctuation.
- **Colons:** Use fullwidth `：` in Chinese prose and labels (`提示：`, `錯誤[{{.Code}}]：`). Keep halfwidth `:` inside literal URLs, timestamps, or key syntax.
- **Ellipsis:** Use `……` in Chinese prose and keep `…` (`U+2026`) when referencing `i18n.Clip` truncation.
- **Numbers:** Go formats numbers as `1,234.5` (comma grouping, dot decimal). Keep SI size units (`B`, `kB`, `MB`, `GB`, `TB`) with a space (`1.5 MB`) and use `毫秒`, `秒`, `分鐘`, `小時` for durations. Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Chinese has no letter case. Write concise noun headings matching English structure (`用法`, `指令`, `全域旗標`, `執行`, `狀態`, `輸入`).

## Confirmation

- `confirm.choices`: `[y/N]` (add `description = "Same as English: ASCII confirmation prompt avoids IME switching"`)
- `confirm.yes`: `是`

Keeping `[y/N]` avoids IME switching on Chinese keyboards. ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR form: `other` only. `CheckCatalogs` refuses `one`, `few`, `many`, and other plural keys.

- Always include the natural Traditional Chinese measure word between `{{.Count}}` and the noun (`{{.Count}} 個檔案`, `{{.Count}} 頁`, `{{.Count}} 筆紀錄`, `{{.Count}} 個影格`).
- **Trap:** Never append `們` to inanimate nouns. Never convert `zh-Hans` automatically without fixing Taiwan vocabulary (`檔案`, `預設`, `快取`, `中繼資料`).

## Terms

| English | `zh-Hant` | Note |
|---|---|---|
| command | `指令` | Taiwan standard; distinct from Mainland `命令` |
| subcommand | `子指令` | |
| flag | `旗標` | |
| switch | `開關` | Boolean flag without a value |
| argument | `引數` | Distinct from `參數` (parameter) |
| provider | `提供者` | |
| domain | `領域` | Command domain; avoid DNS `網域` |
| slug | `slug` | Nicely machine identifier |
| manifest | `資訊清單` | |
| bundled | `內建` | As in `內建於 ncly` |
| skill | `技能` | Keep `ncly skill` untranslated |
| usage | `用法` | Heading: `用法` |
| default | `預設` | Noun: `預設值`; distinct from `預設集` |
| config | `設定` | Taiwan standard; not `配置` |
| shared config | `共用設定` | |
| local config | `本機設定` | |
| key | `金鑰` | API or encryption key; not `密碼` |
| keychain | `鑰匙圈` | Standard Taiwan OS term |
| environment variable | `環境變數` | |
| grant | `授權` | Both noun and verb |
| revoke | `撤銷` | |
| confirmation | `確認` | |
| overwrite | `覆寫` | |
| password | `密碼` | Distinct from `金鑰` |
| encryption | `加密` | |
| dry run | `試執行` | |
| pending check | `待執行檢查` | |
| run | `執行` | |
| run ID | `執行 ID` | Space before `ID` |
| record | `紀錄` | Noun `紀錄`; verb `記錄` |
| lock | `鎖定` | File: `鎖定檔案` |
| timeout | `逾時` | |
| exit code | `結束代碼` | |
| input | `輸入` | File: `輸入檔案` |
| output | `輸出` | File: `輸出檔案` |
| regular file | `一般檔案` | POSIX term; not `常規文件` |
| stage | `暫存` | Temporary staging before atomic publish |
| publish | `發佈` | Final atomic move to destination |
| cache | `快取` | Taiwan standard; not `緩存` |
| prerequisite | `前置需求` | |
| check | `檢查` | |
| doctor report | `doctor 報告` | Keep `doctor` untranslated |
| hint | `提示` | Label: `提示：` |
| warning | `警告` | Label: `警告[{{.Code}}]：` |
| error | `錯誤` | Label: `錯誤[{{.Code}}]：` |
| archive | `封存檔` | |
| compression level | `壓縮層級` | |
| lossless | `無損` | |
| container | `容器` | |
| stream | `串流` | Taiwan standard; not `流` |
| track | `軌道` | Audio, video, or subtitle track |
| frame | `影格` | Video frame; use `框架` for Zstd/FLAC frames |
| frame rate | `影格率` | |
| sample rate | `取樣率` | |
| subtitle | `字幕` | |
| chapter | `章節` | |
| codec | `編解碼器` | |
| encoder | `編碼器` | |
| decoder | `解碼器` | |
| bitrate | `位元率` | Taiwan standard; not `比特率` |
| preset | `預設集` | Distinct from `預設` (`default`) |
| filter | `濾鏡` | Media filter; use `篩選器` for general filters |
| transcode | `轉碼` | |
| metadata | `中繼資料` | Taiwan standard; not `元資料` |
| attachment | `附件` | |
| sidecar | `附屬檔案` | Sibling subtitle or metadata file |
| transcript | `逐字稿` | Speech-to-text transcript |
| page | `頁` | |

## Additional terms

These recurring terms keep vocabulary consistent across core, the SDK, and providers.

| English | `zh-Hant` | Note |
|---|---|---|
| agent | `代理` | AI agent; e.g. `AI 代理` |
| catalog | `訊息目錄` | Translation catalog |
| handler | `處理函式` | Go command handler |
| worker | `工作腳本` | Embedded provider script |
| process | `行程` | OS process; not Mainland `進程` |
| pipe | `管線` | Shell pipe; not Mainland `管道` |
| folder | `資料夾` | Distinct from `directory` (`目錄`) |
| directory | `目錄` | Used when English says `directory` |
| symlink | `符號連結` | Symbolic link |
| queue | `佇列` | Not Mainland `隊列` |
| thread | `執行緒` | CPU or worker thread; not `線程` |
| memory | `記憶體` | Not Mainland `內存` |
| protocol | `通訊協定` | Not Mainland `協議` |
| hardware / software | `硬體` / `軟體` | Not Mainland `硬件` / `軟件` |
| byte | `位元組` | Prose unit; keep `B` for SI sizes |
| bit depth | `位元深度` | Image or video bit depth |
| render | `算繪` | Video or page rendering; not `渲染` |
| pixel | `像素` | |
| keyframe | `關鍵影格` | |
| timeline | `時間軸` | |
| transition | `轉場` | Video clip transition |
| mux / remux | `多工封裝` / `重新封裝` | Muxer `多工封裝器`; demuxer `解多工器` |
| trim / crop | `裁剪` / `裁切` | Time trim vs spatial crop |
| channel layout | `聲道配置` | Audio channel layout |
| normalize | `正規化` | Audio or syntax normalization |
| fullscreen | `全螢幕` | Not Mainland `全屏` |
| playlist | `播放清單` | |
| deinterlace | `去交錯` | |
| passthrough | `直通` | Audio or metadata passthrough |
| linearize | `線性化` | PDF linearization |
| cross-reference | `交叉參照` | PDF xref |
| flatten | `平面化` | PDF annotations or rotation |
| frontmatter | `frontmatter` | YAML frontmatter in `SKILL.md` |
| dictionary | `字典` | Zstandard compression dictionary |
| benchmark | `基準測試` | |
| credit | `額度` | Service account balance |
| reasoning effort | `推理強度` | Agent reasoning effort |
| enter / esc | `enter` / `esc` | Kept with `Same as English:` for key help |
