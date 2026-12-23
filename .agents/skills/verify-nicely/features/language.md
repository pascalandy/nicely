# language

`ncly` renders human text, help pages, reports, errors, numbers, sizes, and confirmations in the active language while keeping JSON machine fields identical. Language selection follows `--lang`, `NCLY_LANG`, `config.local.toml`, `config.toml`, `LC_ALL`, `LC_MESSAGES`, `LANG`, and finally `en`. Any valid language without a catalog falls back to English without error.

## Sub-features

- `language-help` renders root help and provider help in the requested language
- `language-doctor` renders `ncly doctor` in the requested language with aligned columns
- `language-error` renders usage errors in the requested language while keeping command hints unchanged
- `language-precedence` resolves language from `--lang`, `NCLY_LANG`, local config, shared config, `LC_ALL`, `LC_MESSAGES`, and `LANG`
- `language-fallback` falls back to English for valid languages without a catalog, such as `eu`
- `language-chinese` routes `zh_TW` and `zh_HK` to Traditional Chinese and `zh_CN` and `zh_SG` to Simplified Chinese once shipped
- `language-invariance` keeps `--json` exit codes, codes, keys, numbers, identifiers, and `next` identical across `en`, `en-XA`, and translated languages
- `language-confirm` shows localized confirmation choices on a terminal, accepts the local answer and `y`, and refuses another word

## How to get to it (user POV)

- `ncly --lang <tag> --help` and `ncly --lang <tag> skill --help`
- `ncly --lang <tag> doctor`
- `ncly --lang <tag> nope`
- `ncly --lang <tag> describe --json`
- `NCLY_LANG=<tag> ncly --help` and `LANG=<posix> ncly --help`
- `lang = "<tag>"` in `~/.config/nicely/config.toml` and `config.local.toml`
- `ncly --lang <tag> auth grant <service> <slug>` and `ncly --lang <tag> auth revoke <service> <slug>` in a terminal

## Driving it with verify.sh

Preconditions:

- A new run from `just verify`, whose Doctor step passed
- Pick a shipped translation `<lang>` whose catalog exists in the checkout, such as `fr-CA`
- For terminal confirmation steps, `tmux -V` answers and `just verify prepare "$run" agent` installed the first-party providers

- **Help and provider help.** Run `just verify step "$run" language --lang fr-CA --help` and `just verify step "$run" language --lang fr-CA skill --help`. Both exit 0 and show French summaries, headings, and flags with aligned columns.
- **Doctor.** Run `just verify step "$run" language --lang fr-CA doctor`. Exit 0, and every check row and hint line starts its columns at the same display width.
- **Error and command hint.** Run `just verify step "$run" language --lang fr-CA nope`. Exit 2, stderr shows the translated `USAGE_INVALID` message, and the hint stays `ncly --help`.
- **JSON invariance.** Run `just verify step "$run" language --lang en describe auth login --json`, `--lang en-XA describe auth login --json`, and `--lang fr-CA describe auth login --json`. All three exit 0 with identical keys, types, schemas, and identifiers. Only human summaries and the `lang` config value differ.
- **Fallback.** Run `just verify step "$run" language --lang eu --help`. Exit 0, stderr is empty, and stdout matches English.
- **Precedence.** Write `lang = "fr-CA"` to `"$run/scratch/home/.config/nicely/config.toml"` and run `just verify step "$run" language --help`. Stdout is in French. Write `lang = "en"` to `"$run/scratch/home/.config/nicely/config.local.toml"` and repeat. Stdout is in English. Run `NCLY_LANG=fr-CA just verify step "$run" language --help` for French, then `NCLY_LANG=fr-CA just verify step "$run" language --lang en --help` for English. Remove both config files and repeat with `LANG=fr_CA.UTF-8`, `LC_MESSAGES=C`, and `LC_ALL=fr_CA.UTF-8`.
- **Chinese scripts.** Once `zh-Hans` and `zh-Hant` ship, run `LANG=zh_TW.UTF-8 just verify step "$run" language --help` and `LANG=zh_HK.UTF-8 just verify step "$run" language --help`. Both show Traditional Chinese. Run with `LANG=zh_CN.UTF-8` and `LANG=zh_SG.UTF-8`. Both show Simplified Chinese.
- **Terminal confirmation.** After `just verify prepare "$run" agent`, run `just verify tmux "$run" language --answer '[o/N]' non --lang fr-CA auth grant deepgram transcript`. Exit 2 with `CONFIRMATION_REQUIRED`. Repeat with `--answer '[o/N]' o`. Exit 0 and the grant is saved. Run `just verify tmux "$run" language --answer '[o/N]' y --lang fr-CA auth revoke deepgram transcript`. Exit 0 and the grant is removed.

## Gotchas

- Quote bracket prompts such as `'[o/N]'` in `--answer` so the shell does not expand brackets
- Clear `NCLY_LANG`, `LC_ALL`, `LC_MESSAGES`, and `LANG` from the shell before testing lower precedence levels
- `just verify tmux` clears caller locale variables inside the pane, so pass `--lang <tag>` on the command itself
- For CJK and Turkish checks, verify column alignment on both Linux and macOS terminals and inspect `İ` in Turkish headings
