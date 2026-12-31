# Nicely architecture

This file says how Nicely is built: its layers, who owns each part, and where each domain lives.

## Core and providers

Nicely is a small core, and everything it does for a user is a provider. This follows the spirit of Pi v1: a minimal host that is easy to extend and to compose.

- **Core** is the host: dispatch, help, completion, `describe`, `doctor`, `auth` with grants, `run`, and `tap`. It knows no domain.
- **Providers** add commands under their roots, as [Provider identity](contract/provider-identity.md) defines. All of them share one manifest format and one contract, and they run with the rights of the user, because Nicely is not a sandbox. A **bundled** provider is compiled into `ncly`. Only what an agent needs to operate Nicely is bundled: `skill`, with the `nicely` skill and the skills of its topics. An **external** provider is an executable named `ncly-<slug>` beside its manifest. First-party providers live in `providers/` and are indexed in [First-party providers](providers.md). Personal tools can use the same provider format.

[D004](../explanation/decisions/D004-minimal-core.md) defines how default providers ship with Nicely.

## Layers

The parts form layers. Each box names its layer, what it holds, and, in italics, the design word for its role, as [Design vocabulary](architecture/design-vocabulary.md) defines it.

```mermaid
%%{init: {"flowchart": {"nodeSpacing": 20, "rankSpacing": 24, "wrappingWidth": 600, "subGraphTitleMargin": {"top": 8, "bottom": 12}}}}%%
flowchart TB
  accTitle: Nicely's layers
  accDescr: Taps and providers sit on top of Nicely's layered core: the host, services, the contract, and the platform. Each layer depends only on the layers below it.

  subgraph top["Built on top, by anyone"]
    taps["<b>Taps</b><br/>Repositories of provider releases<br/><i>Distribution unit</i>"]
    ext["<b>4 · Providers</b><br/>Commands that compose through the CLI<br/><i>Composition</i>"]
  end

  subgraph core["Provided by Nicely"]
    host["<b>3 · Core, the host</b><br/>Dispatch, help, completion, describe, doctor, auth, run, tap<br/><i>Application layer</i>"]
    svc["<b>2 · Services</b><br/>Config, i18n, program runner, run records<br/><i>Runtime layer</i>"]
    contract["<b>1 · Contract</b><br/>Manifest, environment, answer, exit code, run record<br/><i>Primitives and interface</i>"]
    platform["<b>0 · Platform</b><br/>Durable writes, locks, keychain, process tree<br/><i>Foundation</i>"]
  end

  taps ~~~ ext ~~~ host ~~~ svc ~~~ contract ~~~ platform

  classDef anyone fill:#303446,stroke:#ca9ee6,color:#ffffff
  classDef layered fill:#303446,stroke:#81c8be,color:#ffffff
  class taps,ext anyone
  class host,svc,contract,platform layered
  style top fill:transparent,stroke:#ca9ee6
  style core fill:transparent,stroke:#81c8be
```

- A layer depends only on the layers below it, by importing their packages or relying on their formats. Core still starts providers, through the contract.
- Layers 0 to 2 that providers need form the public SDK in `sdk/`, which core uses too. The keychain stays in core, and keys reach a provider only through grants.
- A provider reaches core through its environment and the CLI, and another provider only through the CLI, the same interface that agents use.
- Adding a domain never edits core.

Core says where a feature lives, not when it ships. [The rolling-wave plan](../../plan/01-project.md) decides timing.

## Code map

Each part has one owner: one package and one spec section.

| Layer | Part | Owns | Package | Spec |
|---|---|---|---|---|
| 4 | Each provider | Preparation, business steps, result verification, catalog, skill, and recovery evidence beneath its provider root | `providers/<name>/` | Its `spec.md` |
| 3 | Provider host | Discovery, manifests, dispatch, answer checks, and grants | `internal/cli/` | [Providers](contract/providers.md) |
| 3 | Core commands | Help, completion, describe, doctor, auth, run, and tap, and core's catalog | `internal/cli/` | [core-spec.md](core-spec.md) |
| 2 | Provider entry | One entry point that serves a provider as `ncly-<slug>` or bundled, the export of its sidecars, and its embedded workers | `sdk/provider/`, `sdk/internal/programs/` | [SDK](contract/sdk.md) |
| 2 | Provider repository | The subcommands of the recipes that its spec lists | `sdk/providerrepo/` | [Provider repository](contract/provider-repository.md) |
| 2 | Wrap helper | One program that a handler runs, such as a worker: its check, input, environment, captured output, and failures | `sdk/wrap/` | [Wrapped programs](contract/wrap.md) |
| 2 | Markdown | Line numbers, headings, fences, links, code spans, and table cells for repository checks | `sdk/markdown/` | [Analyzers](contract/analyzers.md) |
| 2 | Analyzers | The Go analyzers that core's `just lint` and `providerrepo check` run through `go vet -vettool` | `sdk/analysis/` | [Analyzers](contract/analyzers.md) |
| 2 | Test kit | The tests of a provider repository: its checks, its scenarios, and an install into scratch folders | `sdk/providertest/` | [Test kit](contract/test-kit.md) |
| 2 | TLC runner | The pinned TLC that checks the TLA+ models of a repository, and the record that `just check` reads | `sdk/verification/` | [Formal models](contract/formal-models.md) |
| 2 | Command line | Declarations turned into commands, global flags, help pages, forms for missing values, and answers printed | `sdk/command/` | [Command descriptions](contract/command-descriptions.md), [Output](contract/output.md) |
| 2 | Program runner | Child environment, process groups and sessions, captured output, timeouts, signals, process cleanup, and the program check that doctor and status commands share | `sdk/runner/` | [Programs that ncly runs](contract/programs-that-ncly-runs.md), [Required programs](core-spec.md#required-programs) |
| 2 | Record support | Run IDs, durable records, step transitions, execution locks, and result publication | `sdk/` | [Operations](contract/operations.md) |
| 2 | Config | Shared and local config files, environment, flags, and XDG paths | `sdk/config/` | [Configuration](contract/configuration.md) |
| 2 | i18n | Catalogs, lookup, plurals, and number, size, and date formats, and the SDK's own catalog | `sdk/i18n/` | [Configuration](contract/configuration.md) |
| 2 | Interactive parts | The shared styles, forms, and screens | `sdk/tui/` | [dev-preferences.md](dev-preferences.md#decide-the-look-with-a-published-mockup) |
| 1 | Contract | Answer, answer check, error registry, exit codes, modes, declarations, manifests, and streams | `sdk/contract/` | [contract.md](contract.md) |
| 0 | Platform | Durable writes, verified file publication, locks and process tree. [COR-629](ideas.md#core-ideas) would add the OS trash | `sdk/platform/` | [Publication](contract/publication.md#one-local-file), [Record format](contract/record-format.md), [Programs that ncly runs](contract/programs-that-ncly-runs.md) |
| 0 | PDF check | The structure of a PDF that a provider wrote, before its publication | `sdk/pdf/` | [Publication](contract/publication.md#one-local-file) |
| 0 | Keychain | Keys in the OS keychain, which reach a provider only through grants, and the time limit of each keychain call | `internal/keychain/` | [Keys](contract/keys.md), [Programs that ncly runs](contract/programs-that-ncly-runs.md) |

A later shared service starts in `sdk/`. Core keeps in `internal/` only what a provider never runs: the host, core's commands and catalog, and the keychain. [The rolling-wave plan](../../plan/01-project.md) records when each implementation arrives.

[Other folders](architecture/other-folders.md) says what each folder outside the code map holds, such as `cmd/ncly/`, `testdata/`, `template/`, and `tools/`.

## Verification

Three owners verify Nicely: core, the template, and each provider.
Each correction lands at the highest of four verification levels that can prevent it: code, checks, prose, then QA and UAT.
[D067](../explanation/decisions/D067-share-verification-rules.md) chooses the owner of a check.
[D068](../explanation/decisions/D068-verification-map.md) maps each owner and level to its mechanism, and names the three measures.

## Domains and commands

| Command | What it does | Kind |
|---|---|---|
| `completion` | Prints shell completion scripts | core |
| `describe` | Describes installed commands and their capabilities | core |
| `doctor` | Checks tools, keys, providers, and components | core |
| `auth` | Stores keys and grants them to providers | core |
| `run` | Lists and inspects recorded operations | core |
| `tap` | Would install providers from a tap. See [COR-622](ideas.md#core-ideas) | core |
| `skill` | Lists, views, and checks skills for agents, including the bundled `nicely` skills | bundled |
| `agent` | Runs one trusted Codex task with model and effort settings | external |
| `transcript` | Transcribes one selected YouTube video | external |
| `docs` | Would show selected project docs in one local site. See [XT-104](ideas.md#parked-providers) | external |

[First-party providers](providers.md) lists all one hundred fifty-two providers in `providers/` (`skill`, `agent`, `transcript`, `eagle`, and the one hundred forty-eight distilled CLI providers).
`just test-docs` checks this list against `providers/*/manifest.toml`.
The [tool graph](../tool-graph/README.md) records each tool that Nicely could distill, its status, and how it installs.
[Command tree](core-spec.md#command-tree) lists the names that core reserves. `transcript` is not the first thing a visitor should try, because it needs a Deepgram key.
[M18](../milestones/M18-extension-template.md) shipped the provider template before standalone repositories such as `ncly-video-convert` and `ncly-image-shrink`.
The backlog tracks [Markdown view](ideas.md#parked-providers), [image shrink](ideas.md#shipped-legacy-items), and [additional video and image jobs](ideas.md#provider-ideas).
