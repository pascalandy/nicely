# Nicely

![Isometric drawing of a person at an oak desk under a lakeside roof pergola, reaching for pliers on a pegboard of tools beside terminal screens](docs/assets/hero-v2a.png)

A curated, multilingual CLI toolbox that humans and AI agents operate equally well. The command is `ncly`.

## Install

On macOS:

```bash
brew install pascalandy/tap/ncly
```

On Linux, install the release archive from the [releases page](https://github.com/pascalandy/nicely/releases).
Releases ship `ncly` and its bundled `skill` provider.
From a checkout, `just install` builds `ncly` and all sixty-three external first-party providers.
See [Install Nicely](docs/how-to/installation.md) for Linux steps, shell completion, and standalone providers.

## Set up your agent

Add this line to your agent instructions, such as `AGENTS.md` or `CLAUDE.md`:

```text
When asked to use nicely, run ncly skill view nicely
```

If your agent loads skills, copy [the use-nicely skill](skills/use-nicely/SKILL.md) into its skills folder.
Your agent then calls `ncly` on its own when you ask for a provider task.

## Use it

Ask your agent:

```text
Use nicely to <your task>.
```

Or inspect your installed commands directly:

```bash
ncly --help
ncly describe --json
ncly doctor
```

Runnable commands support interactive forms in a terminal and structured JSON with `--json --no-input`.
`--help`, `--version`, and `ncly completion` always emit text.

## What ships today

Nicely combines a small Go core with external `ncly-<slug>` providers:

- Core commands: `auth`, `completion`, `describe`, `doctor`, and `run`, plus the bundled `skill` provider
- Established first-party providers: `agent` (Codex tasks) and `transcript` (YouTube transcription with Deepgram)
- Distilled audio providers in `providers/`: `flac`, `lame`, `opustools`, `rsgain`, `songsee`, and `sox`
- Distilled video providers in `providers/`: `autoeditor`, `editly`, `ffmpeg`, `handbrake`, `mediainfo`, `mkvtoolnix`, `mpv`, and `subliminal`
- Distilled image providers in `providers/`: `avifenc`, `cjxl`, `exiftool`, `graphicsmagick`, `imagemagick`, `jpegoptim`, `libheif`, `oxipng`, and `pngquant`
- Distilled drawing and barcode providers in `providers/`: `librsvg`, `potrace`, `qrencode`, and `zbar`
- Distilled PDF providers in `providers/`: `ghostscript`, `img2pdf`, `poppler`, `qpdf`, and `weasyprint`
- Distilled document and language providers in `providers/`: `hunspell`, `jrnl`, `scanimage`, and `tesseract`
- Distilled data and calculation providers in `providers/`: `duckdb`, `jq`, `qalculate`, `sqlite`, and `yq`
- Distilled archive providers in `providers/`: `atool`, `gzip`, `ouch`, `sevenzip`, `tar`, `unrar`, `xorriso`, `xz`, and `zstd`
- Distilled file and disk providers in `providers/`: `ddrescue`, `duf`, `dust`, `fd`, `ncdu`, `rename`, `testdisk`, and `trashcli`
- Distilled password, encryption, and privacy provider in `providers/`: `oathtool`
- Distilled task and calendar provider in `providers/`: `taskwarrior`
- Distilled map and web provider in `providers/`: `monolith`
- Standalone external providers built from the Copier template, such as `ncly-video-convert` and `ncly-image-shrink`

The sixty-one distilled CLI providers build with `just install` and pass offline Go tests.
Their live verification uses the distillation records introduced in [W27B](plan/waves/W27B-provider-distillation.md).
See [First-party providers](docs/reference/providers.md) for prerequisites, keys, and verification details.

## Keys

Providers that call paid or private services require a key granted by a human.
Store a key in the system keychain or inject `<SERVICE>_API_KEY` through a secret broker such as `fnox exec`:

```bash
ncly auth login deepgram
ncly auth grant deepgram transcript
```

Nicely never writes keys into config files.
See [Manage keys and grants](docs/how-to/keys.md) for SSH setups, revocation, and diagnostics.

## Documentation

Start with the [documentation map](docs/INDEX.md) or jump straight to a guide:

- [Install Nicely](docs/how-to/installation.md): Homebrew, Linux archives, completions, and checkout builds
- [Manage keys and grants](docs/how-to/keys.md): OS keychain, environment variables, and per-provider grants
- [Commands and skills](docs/reference/commands.md): core commands, global flags, bundled skills, and cancellation
- [First-party providers](docs/reference/providers.md): all sixty-four in-repo providers and live discovery commands
- [How Nicely works](docs/explanation/how-nicely-works.md): minimal core, two faces, provider template, and verification layers
- [Add an official provider](docs/how-to/official-provider.md): propose or distill a new CLI or HTTP API provider

## Privacy

Current builds send no telemetry.
`ncly` contacts an external service only when a command you run requires it, such as Deepgram for `ncly transcript`.
Decision [D085](docs/explanation/decisions/D085-logging-and-telemetry.md) plans local structured logging in [W26](plan/waves/W26-local-logging-foundation.md) and opt-out pseudonymous telemetry before v1.0.0 in [W27](plan/waves/W27-outbound-telemetry-worker.md).

## Contributing

Issues and pull requests are welcome.
Read [AGENTS.md](AGENTS.md) for repository workflow and checks. See the [project plan](plan/01-project.md) for active waves.

To contribute an official provider, start with the [request](docs/how-to/official-provider.md#the-prompt).
Authors follow the [distillation skill](.agents/skills/distill-a-provider/SKILL.md) and [check their work](docs/how-to/official-provider.md#check-the-work-at-each-step).
Reviewers use the [review checklist](.agents/skills/distill-a-provider/review.md).

## License

MIT. See [LICENSE](LICENSE).
