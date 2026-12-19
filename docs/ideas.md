# Deferred ideas and parked scope

Which deferred ideas, revisit conditions, and parked items sit outside the active rolling-wave plan?

Active planning lives in [plan/01-project.md](../plan/01-project.md).
Future waves track looks and themes ([W28](../plan/waves/W28-looks-and-themes.md)), i18n ([W29](../plan/waves/W29-i18n.md), [W31](../plan/waves/W31-more-languages.md), [W32](../plan/waves/W32-cjk-languages.md)), AUR ([W30](../plan/waves/W30-aur-package.md)), and custom providers ([W801](../plan/waves/W801-custom-providers.md)).
This single page replaces the legacy `docs/backlog/` folder and keeps each revisit condition without promising delivery.

## Core ideas

| ID | Idea | Revisit when |
|---|---|---|
| `COR-601` | Routines | A repeated sequence in an installed provider needs a named shortcut |
| `COR-602` | Remote commands | A remote task needs Nicely, or a remote command needs a key |
| `COR-603` | Launcher | Several everyday commands ship and finding one becomes a recurring problem |
| `COR-604` | Help by intent | Root help lists more than ten commands, after a mockup Pascal picks |
| `COR-605` | `--explain` | Everyday domains wrap several tools |
| `COR-606` | `ncly tools` | Everyday domains ship |
| `COR-607` | Aliases | A command feels too long in daily use |
| `COR-608` | Completion after `--` | A user hits it, or a command group takes arguments |
| `COR-609` | Project config | A project needs its own command settings or paths |
| `COR-610` | `ncly config` | Agents edit the config by hand often enough to break it |
| `COR-611` | First-run experience | Everyday domains ship |
| `COR-612` | Terminal demos | Everyday domains ship |
| `COR-613` | Record check in core | A tap carries a provider that does not use the Go SDK |
| `COR-614` | Answer limits | A tap carries a provider that does not use the Go SDK |
| `COR-615` | Hooks | A need appears that core, SDK, and the owning provider cannot meet |
| `COR-616` | Progress events | Live progress adds value beyond the saved run record |
| `COR-617` | Other provider languages | The TypeScript Effect v4 pilot of [D072](north-star/decisions/D072-provider-languages.md) starts |
| `COR-618` | Worker cache | A measured extraction cost slows a command |
| `COR-619` | One duration parser | A change touches `ncly doctor --timeout`, or a third command takes `--timeout` |
| `COR-620` | Nested deadlines and cleanup | An approved summary slice calls a nested recorded command |
| `COR-621` | Resume (SDK part) | A selected command has useful partial work that needs `ncly run resume` |
| `COR-622` | Taps and install-time offer | Users without a source checkout need provider installs via `ncly tap` |
| `COR-623` | Man pages | A user asks, or Nicely applies to homebrew-core |
| `COR-624` | Build provenance | Strangers install from release archives |
| `COR-626` | `homebrew-core` | Nicely meets Homebrew notability rules |
| `COR-627` | `--ask-for-help` | Revisit condition open; see GitHub issue #9 |
| `COR-628` | Compact describe | A new contract version is planned (#375) |
| `COR-629` | OS trash | The first command that deletes a user file ships (#447) |
| `COR-630` | Core diagnostics | The first core command needs debug or verbose stderr details (#447) |
| `COR-631` | Tool credit | The next wrapping command adds SDK tool credit (#447) |
| `COR-632` | Provider dependency graph | A second provider needs `uv`, or the first foundational provider starts |
| `COR-633` | Install class | An agent misjudges an install command from its words |
| `COR-634` | Release bootstrap | A user without Go asks for a first-party provider |
| `COR-635` | Progress record validator | Covered in W27B; extend if external pilots write progress records |
| `COR-636` | Upstream scan | Periodic upstream monitoring when multiple providers track upstream versions |
| `COR-637` | Upstream fix suggestion | A live provider hits a tool gap it cannot compensate |
| `COR-638` | One dry-run answer shape | Contract version 2 is prepared ([D076](north-star/decisions/D076-rename-before-pilot.md)) |
| `COR-639` | Flag suggestion | A recorded agent session loses a call to a mistyped flag |
| `COR-640` | Describe near path | `COR-639` is planned |
| `COR-641` | Linux one-command install | A Linux user asks, or release archives change |
| `COR-642` | Custom providers | Tracked in [W801](../plan/waves/W801-custom-providers.md) ([D083](north-star/decisions/D083-official-and-custom-providers.md)) |
| `COR-643` | Task ladders | Two distilled tools serve one task ([D084](north-star/decisions/D084-task-ladders.md)) |
| `COR-644` | Live balance | A second paid service exposes a free balance endpoint |

## Provider ideas

| ID | Provider | Revisit when |
|---|---|---|
| `XT-601` | `ignite` | Pascal starts his next new project |
| `XT-602` | Video and image jobs | Another video or image operation follows `ncly-image-shrink` |
| `XT-603` | Transcript on `uv` Python | First prerequisite slice before a second provider needs Python |

## Parked providers

- **`XT-103` Markdown view.** Parked. Pascal builds a default provider wrapping Glow to render local Markdown files.
- **`XT-104` Docs hub.** Parked from M24. Explicit `ncly docs serve <project...>` local view; parked until a recurring cross-project reading task exists.

## Deferred work

- **`XT-102` (`transcript`).** Deferred: Go port if Python blocks releases, and structured summaries once a tools-off path exists ([D028](north-star/decisions/D028-outside-text.md)). Also deferred: Omarchy and other inputs, live Deepgram key check, and recovery of a lost final message.
- **`XT-105` (`skill`).** Deferred: `ncly skill pack`, `index`, `run`, MCP server, and key checks for skills.
- **`XT-106` (`agent`).** Deferred: other harnesses (Claude, Pi, Grok, OpenCode), Codex API key, named profiles, untrusted `--input`, and snapshots.

## Shipped legacy items

Legacy 1xx items delivered before Rolling Wave Planning converged in `plan/01-project.md`:

- `COR-101` release checks, `COR-103` verification loop, `COR-104` verification map (adoption UAT and gate review stay open on GitHub)
- `XT-101` `ncly-video-convert` (standalone repo), `XT-102` `transcript`, `XT-105` `skill`, `XT-106` `agent`, `XT-107` `ncly-image-shrink` (standalone repo, Epic #494)
- Frozen milestone records live in [docs/milestones/](milestones/README.md)
