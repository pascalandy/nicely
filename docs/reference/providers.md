# First-party providers

Which providers live in this repository, what do they require, and how do you inspect their commands?

This page and its theme pages are checked against every `providers/*/manifest.toml` in `just test-docs`.
Run `ncly describe <provider> --json` to list a provider's commands, and a leaf path such as `ncly describe qpdf check --json` for flags and schemas.
Run `ncly doctor <provider>` to check prerequisites, `ncly skill view <provider>` for an external provider skill, or `ncly skill view nicely` for bundled skills.

## First-party providers

`skill` compiles into `ncly`.
`just install` builds all one hundred fifty-one external providers into `~/.local/share/nicely/extensions/` (or `$XDG_DATA_HOME/nicely/extensions/`).

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `agent` | external | `codex` | none | none | Run trusted tasks through Codex | Established ([spec](../../providers/agent/spec.md)) |
| `eagle` | external | none | none | none | Inspect Eagle 4 folders and generate resumable image descriptions with LM Studio | Established ([spec](../../providers/eagle/spec.md)) |
| `skill` | bundled | none | none | none | Find, view, and check the skills that teach agents | Established ([spec](../../providers/skill/spec.md)) |
| `transcript` | external | `uv`, `python3` | none | `deepgram` | Transcribe YouTube videos with Deepgram | Established ([spec](../../providers/transcript/spec.md)) |

Each other provider has its row on the page of its theme:

- [Audio](providers/audio.md)
- [Video](providers/video.md)
- [Image](providers/images.md)
- [Drawing and barcode](providers/drawings.md)
- [PDF](providers/pdf.md)
- [Document and language](providers/documents.md)
- [Data and calculation](providers/data.md)
- [Archive](providers/archives.md)
- [File and disk](providers/files.md)
- [Password, encryption, and privacy](providers/security.md)
- [Task and calendar](providers/tasks.md)
- [Mail](providers/mail.md)
- [System](providers/system.md)
- [Map and web](providers/web.md)
- [Bun, Go, and Python projects, builds, and packages](providers/packages.md)

[Inspect providers](providers/inspect.md) holds the live commands, the check of the offline records, and the providers outside this repository.
