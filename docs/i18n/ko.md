# Korean (`ko`)

How should Nicely text be translated into Korean?

This guide extends the shared rules in [README.md](README.md) for `ko`.

## Register and address

Use formal polite `합니다` style (`합쇼체`) for all full sentences, avoiding second-person pronouns such as `당신`.
Use concise nominal phrases in command, flag, and argument summaries so help tables stay compact and natural.

## Grammar and real examples

- **Command summary:** Concise nominal phrase ending in a verbal noun, no trailing period.
  - `auth.login.summary` (`Store the key of a service in the keychain`): `서비스 키를 키체인에 저장`
- **Flag summary:** Concise nominal phrase without a trailing period.
  - `flag.dry_run` (`Show the planned effects and pending checks without running`): `실행하지 않고 예정된 효과와 보류 중인 검사 표시`
- **Argument summary:** Concise noun phrase without a trailing period.
  - `auth.service` (`Service of the key, such as deepgram`): `키의 서비스 (예: deepgram)`
- **Hint:** Polite `합니다` imperative (`〜하십시오.`), ending with a period unless it is a bare command.
  - `confirm.hint` (`Pass --force to replace the file, or choose another output path.`): `파일을 교체하려면 --force 플래그를 전달하거나 다른 출력 경로를 선택하십시오.`
- **Error:** Formal `합니다` declarative sentence with a Korean head noun after each placeholder, ending with a period.
  - `key.missing` (`No key for {{.Service}} in {{.Variable}} or the keychain.`): `{{.Variable}} 변수와 키체인에 {{.Service}} 서비스의 키가 없습니다.`
- **Dry-run result:** Formal `〜할 예정입니다.` planned phrasing, ending with a period.
  - `auth.planned_login` (`Would store a key for {{.Service}} in the keychain.`): `{{.Service}} 서비스의 키를 키체인에 저장할 예정입니다.`

## Typography

- **Quotes:** Use straight double quotes (`"값"`) in CLI output.
- **Spaces:** Follow standard Korean word spacing and put a space after commas and colons, with no space before `:`, `;`, `!`, or `?`.
- **Colons:** Attach `:` directly to the preceding word (`오류[{{.Code}}]:`, `힌트:`).
- **Ellipsis:** Use `…` (`U+2026`) with no preceding space (`값…`), matching `i18n.Clip`.
- **Numbers:** Go formats numbers as `1,234.5` (comma grouping, dot decimal). Keep SI size units (`B`, `kB`, `MB`, `GB`, `TB`) with a space (`1.5 MB`) and use `ms`, `초`, `분`, `시간` for durations. Keep ISO 8601 dates (`2026-10-06`).
- **Headings:** Korean has no letter case. Write concise noun headings matching English structure (`사용법`, `명령`, `전역 플래그`, `실행`, `상태`, `입력`).
- **Particles around placeholders:** Korean particles (`은/는`, `이/가`, `을/를`, `으로/로`) depend on the final consonant (`받침`) of the preceding word. Never attach a particle directly to `{{.Path}}`, `{{.Service}}`, or `{{.Domain}}`. Place a Korean head noun after the placeholder (`{{.Path}} 파일`, `{{.Service}} 서비스`) and attach the particle to that noun.

## Confirmation

- `confirm.choices`: `[y/N]` (add `description = "Same as English: ASCII confirmation prompt avoids IME switching"`)
- `confirm.yes`: `예, 네`

Keeping `[y/N]` avoids IME switching on Korean keyboards. ASCII `y` and `yes` always confirm in code.

## Plurals

Required CLDR form: `other` only. `CheckCatalogs` refuses `one`, `few`, `many`, and other plural keys.

- Use the natural Korean counter after `{{.Count}}` (`파일 {{.Count}}개`, `{{.Count}}페이지`, `{{.Count}}프레임`, `항목 {{.Count}}건`).
- **Trap:** Omit the plural marker `들` when a numeral and counter already state the count.

## Terms

| English | `ko` | Note |
|---|---|---|
| command | `명령` | |
| subcommand | `하위 명령` | |
| flag | `플래그` | |
| switch | `스위치` | Boolean flag without a value |
| argument | `인수` | Distinct from `매개변수` (parameter) |
| provider | `프로바이더` | |
| domain | `도메인` | |
| slug | `슬러그` | Nicely machine identifier |
| manifest | `매니페스트` | |
| bundled | `내장` | As in `ncly에 내장됨` |
| skill | `스킬` | Keep `ncly skill` untranslated |
| usage | `사용법` | Heading: `사용법` |
| default | `기본값` | Modifier: `기본` |
| config | `설정` | |
| shared config | `공유 설정` | |
| local config | `로컬 설정` | |
| key | `키` | API or encryption key; not `비밀번호` |
| keychain | `키체인` | Standard OS keychain term |
| environment variable | `환경 변수` | |
| grant | `권한 부여` | Verb: `허용하다` or `부여하다` |
| revoke | `권한 취소` | Verb: `철회하다` or `취소하다` |
| confirmation | `확인` | |
| overwrite | `덮어쓰기` | Verb: `덮어쓰다` |
| password | `비밀번호` | Distinct from `키` and `암호화` |
| encryption | `암호화` | |
| dry run | `모의 실행` | |
| pending check | `보류 중인 검사` | |
| run | `실행` | |
| run ID | `실행 ID` | Space before `ID` |
| record | `기록` | Distinct from log (`로그`) |
| lock | `잠금` | |
| timeout | `시간 제한` | |
| exit code | `종료 코드` | |
| input | `입력` | File: `입력 파일` |
| output | `출력` | File: `출력 파일` |
| regular file | `일반 파일` | POSIX term; not a directory or symlink |
| stage | `스테이징` | Temporary staging before atomic publish |
| publish | `게시` | Final atomic move to destination |
| cache | `캐시` | |
| prerequisite | `사전 요구 사항` | |
| check | `검사` | |
| doctor report | `doctor 보고서` | Keep `doctor` untranslated |
| hint | `힌트` | Label: `힌트:` |
| warning | `경고` | Label: `경고[{{.Code}}]:` |
| error | `오류` | Label: `오류[{{.Code}}]:` |
| archive | `아카이브` | |
| compression level | `압축 수준` | |
| lossless | `무손실` | |
| container | `컨테이너` | |
| stream | `스트림` | |
| track | `트랙` | Audio, video, or subtitle track |
| frame | `프레임` | Video or Zstd/FLAC frame |
| frame rate | `프레임 속도` | |
| sample rate | `샘플링 속도` | |
| subtitle | `자막` | |
| chapter | `챕터` | |
| codec | `코덱` | |
| encoder | `인코더` | |
| decoder | `디코더` | |
| bitrate | `비트레이트` | |
| preset | `프리셋` | Distinct from `기본값` |
| filter | `필터` | |
| transcode | `트랜스코딩` | Verb: `트랜스코딩하다` |
| metadata | `메타데이터` | |
| attachment | `첨부 파일` | |
| sidecar | `사이드카 파일` | Sibling subtitle or metadata file |
| transcript | `전사본` | Speech-to-text transcript |
| page | `페이지` | |

## Additional terms

These recurring terms were decided during the `sdk`, `core`, and provider translations to keep every catalog consistent.

| English | `ko` | Note |
|---|---|---|
| folder | `폴더` | Used when English writes `folder` |
| directory | `디렉터리` | Used when English writes `directory` |
| executable | `실행 파일` | |
| handler | `핸들러` | |
| worker | `워커` | Embedded provider script or thread |
| catalog | `카탈로그` | |
| completion | `자동 완성` | Shell or form completion |
| shorthand | `단축 플래그` | Single-letter flag |
| component | `구성 요소` | Doctor check component |
| endpoint | `엔드포인트` | |
| item | `항목` | Batch item or list entry |
| batch | `일괄 작업` | Multi-item invocation |
| pipe | `파이프` | |
| terminal | `터미널` | |
| shell | `셸` | |
| schema | `스키마` | |
| service | `서비스` | External auth service |
| language tag | `언어 태그` | |
| pass / fail | `통과` / `실패` | Doctor and status check labels |
| pending | `보류 중` | Dry-run pending check label |
| granted / not granted | `부여됨` / `미부여` | Auth grant status labels |
| muxer / demuxer | `먹서` / `디먹서` | |
| filtergraph | `필터그래프` | |
| pixel format | `픽셀 형식` | |
| timeline | `타임라인` | |
| specification | `사양` | Editly JSON5 spec |
| queue | `대기열` | HandBrake queue |
| linearization | `선형화` | QPDF web optimization |
| frontmatter | `프런트매터` | Skill YAML block |
| boolean / integer | `불리언` / `정수` | |
| symlink | `심볼릭 링크` | |
| `enter` / `esc` | `enter` / `esc` | Kept with `Same as English` to match `ctrl+e` |
