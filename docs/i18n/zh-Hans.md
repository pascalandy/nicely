# Simplified Chinese (`zh-Hans`)

How should Nicely text be translated into Simplified Chinese?

This guide extends the shared rules in [README.md](README.md) for `zh-Hans`.

## Register and address

Use neutral, concise technical Simplified Chinese and omit personal pronouns whenever possible.
Use polite `您` only when a sentence must directly address the user.

## Grammar and real examples

- **Command summary:** Concise verb-object phrase without a trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `将服务密钥存入钥匙串`
- **Flag summary:** Concise verb-object phrase or noun phrase without a trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `显示计划效果和待定检查但不执行`
- **Argument summary:** Concise noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `密钥所属服务，例如 deepgram`
- **Hint:** Direct action sentence ending with a fullwidth period (`。`) unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `传入 --force 以替换文件，或选择其他输出路径。`
- **Error:** Direct declarative sentence with neutral wording around placeholders, ending with `。`.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `在 {{.Variable}} 和钥匙串中均未找到 {{.Service}} 的密钥。`
- **Dry-run result:** `将` + planned action phrase, ending with `。`.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `将在钥匙串中存储 {{.Service}} 的密钥。`

## Typography

- **Quotes:** Use Chinese double quotes (`“值”`) in prose. Use straight ASCII quotes only inside literal command syntax.
- **Spaces:** Put one halfwidth space between Chinese characters and Latin letters, digits, flags, or placeholders (`传入 --force 以替换`). Put no space around fullwidth punctuation.
- **Colons:** Use fullwidth `：` in Chinese prose and labels (`提示：`, `错误[{{.Code}}]：`). Keep halfwidth `:` inside literal URLs, timestamps, or key syntax.
- **Ellipsis:** Use `……` in Chinese prose and keep `…` (`U+2026`) when referencing `i18n.Clip` truncation.
- **Numbers:** Go formats numbers as `1,234.5` (comma grouping, dot decimal). Keep SI size units (`B`, `kB`, `MB`, `GB`, `TB`) with a space (`1.5 MB`) and use `毫秒`, `秒`, `分钟`, `小时` for durations. Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Chinese has no letter case. Write concise noun headings matching English structure (`用法`, `命令`, `全局标志`, `运行`, `状态`, `输入`).

## Confirmation

- `confirm.choices`: `[y/N]` (add `description = "Same as English: ASCII confirmation prompt avoids IME switching"`)
- `confirm.yes`: `是`

Keeping `[y/N]` avoids IME switching on Chinese keyboards. ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR form: `other` only. `CheckCatalogs` refuses `one`, `few`, `many`, and other plural keys.

- Always include the natural Chinese measure word between `{{.Count}}` and the noun (`{{.Count}} 个文件`, `{{.Count}} 页`, `{{.Count}} 条记录`, `{{.Count}} 帧`).
- **Trap:** Never append `们` to inanimate nouns.

## Terms

| English | `zh-Hans` | Note |
|---|---|---|
| command | `命令` | Mainland standard; not `指令` |
| subcommand | `子命令` | |
| flag | `标志` | Distinct from `选项` |
| switch | `开关` | Boolean flag without a value |
| argument | `参数` | |
| provider | `提供程序` | |
| domain | `领域` | Command domain; avoid DNS `域名` |
| slug | `slug` | Nicely machine identifier |
| manifest | `清单` | |
| bundled | `内置` | As in `内置于 ncly` |
| skill | `技能` | Keep `ncly skill` untranslated |
| usage | `用法` | Heading: `用法` |
| default | `默认` | Noun: `默认值`; distinct from `预设` |
| config | `配置` | |
| shared config | `共享配置` | |
| local config | `本地配置` | |
| key | `密钥` | API or encryption key; not `密码` |
| keychain | `钥匙串` | Standard Mainland OS term |
| environment variable | `环境变量` | |
| grant | `授权` | Both noun and verb |
| revoke | `撤销` | |
| confirmation | `确认` | |
| overwrite | `覆盖` | |
| password | `密码` | Distinct from `密钥` |
| encryption | `加密` | |
| dry run | `试运行` | |
| pending check | `待定检查` | |
| run | `运行` | |
| run ID | `运行 ID` | Space before `ID` |
| record | `记录` | |
| lock | `锁` | File: `锁文件` |
| timeout | `超时` | |
| exit code | `退出码` | |
| input | `输入` | File: `输入文件` |
| output | `输出` | File: `输出文件` |
| regular file | `常规文件` | POSIX term; not a directory or symlink |
| stage | `暂存` | Temporary staging before atomic publish |
| publish | `发布` | Final atomic move to destination |
| cache | `缓存` | Mainland standard; not `快取` |
| prerequisite | `前置条件` | |
| check | `检查` | |
| doctor report | `doctor 报告` | Keep `doctor` untranslated |
| hint | `提示` | Label: `提示：` |
| warning | `警告` | Label: `警告[{{.Code}}]：` |
| error | `错误` | Label: `错误[{{.Code}}]：` |
| archive | `归档` | File: `归档文件` |
| compression level | `压缩级别` | |
| lossless | `无损` | |
| container | `容器` | |
| stream | `流` | Mainland standard; not `串流` |
| track | `轨道` | Audio, video, or subtitle track |
| frame | `帧` | Video or Zstd/FLAC frame |
| frame rate | `帧率` | |
| sample rate | `采样率` | |
| subtitle | `字幕` | |
| chapter | `章节` | |
| codec | `编解码器` | |
| encoder | `编码器` | |
| decoder | `解码器` | |
| bitrate | `比特率` | |
| preset | `预设` | Distinct from `默认` |
| filter | `滤镜` | Media filter; use `过滤器` for general filters |
| transcode | `转码` | |
| metadata | `元数据` | Mainland standard; not `中继资料` |
| attachment | `附件` | |
| sidecar | `附属文件` | Sibling subtitle or metadata file |
| transcript | `转录文本` | |
| page | `页` | |

## Additional domain terms

| English | `zh-Hans` | Note |
|---|---|---|
| agent | `智能体` | AI agent; distinct from `提供程序` |
| item | `条目` | Run or batch item; avoids `项目` |
| symlink | `符号链接` | POSIX symbolic link |
| frontmatter | `前置元数据` | YAML block in `SKILL.md` |
| reasoning effort | `推理强度` | `agent` provider `--effort` |
| subtitle provider | `字幕提供方` | External subtitle service in `subliminal` |
| metadata refiner | `元数据优化器` | `subliminal` metadata backend |
| page segmentation mode | `页面分割模式` | `tesseract` `--psm` |
| dictionary | `字典` | `zstd` dictionary and PDF info dictionary |
| benchmark | `基准测试` | `zstd` and `ffmpeg` |
| linearization | `线性化` | `qpdf` progressive PDF layout |
| cross-reference | `交叉引用` | `qpdf` xref table and streams |
| annotation | `批注` | PDF annotation in `qpdf` |
| flatten | `拼合` | PDF annotations, forms, or rotation |
| stamp | `印章` | PDF overlay or underlay source |
| muxer / demuxer | `复用器` / `解复用器` | `mpv` and `ffmpeg` |
| remux | `重封装` | `ffmpeg` stream copy across containers |
| filtergraph | `滤镜图` | `ffmpeg` media filter chain |
| bitstream filter | `比特流过滤器` | `ffmpeg` coded-stream filter |
| codec profile | `配置档` | Video codec profile; distinct from `配置文件` |
| mpv profile | `配置方案` | Built-in `mpv` `--profile` |
| tune | `微调` | `handbrake` encoder or filter tune |
| deinterlace | `去隔行` | `handbrake` video filter |
| denoise | `降噪` | `handbrake` video filter |
| anamorphic | `变形` | `handbrake` pixel aspect mode |
| mixdown | `混缩` | `handbrake` audio channel mixdown |
| passthrough | `直通` | `handbrake` stream or metadata copy |
| timeline | `时间线` | `autoeditor` edit timeline |
| clip | `片段` | `autoeditor`, `editly`, and `ffmpeg` |
| transition | `转场` | `autoeditor` and `editly` |
| layer | `图层` | `avifenc` and `editly` |
| bit depth | `位深` | `avifenc` and `mpv` |
| chroma subsampling | `色度子采样` | `mpv` and video encoders |
| colorspace | `色彩空间` | `mpv` and `handbrake` |
| two-pass / multi-pass | `两遍编码` / `多遍编码` | `ffmpeg` and `handbrake` |
| disposition | `流属性` | `ffmpeg` stream disposition |
| time base | `时间基` | `ffmpeg` and `autoeditor` |
