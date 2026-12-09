# Commands and providers

Nicely is a small core that providers add commands to, in the spirit of Pi.
Core brings `describe`, `doctor`, `auth`, and `run`. It bundles `skill`, which agents use to learn Nicely.
External providers supply other commands under the [provider contract](north-star/contract/providers.md).

The first `agent` command runs one trusted task through Codex. The first `transcript` command transcribes one explicitly selected YouTube video. A checkout installs the providers with `just install`. Each capability starts with its smallest useful path; additional harnesses, transcript summaries, and taps remain in the [backlog](backlog/README.md).

Named providers share domain help, completion, and describe, such as `video convert` and `video subtitle`.
Read their skills by slug, such as `ncly skill view video-convert`.
Configuration, doctor components, and key grants use each provider's slug independently.
For example, `ncly doctor video-subtitle` checks that provider, and `ncly auth grant deepgram video-subtitle` grants only its key access.
Existing whole-domain grants keep working without migration.
The template creates named repositories with `--data domain=video --data name=convert`, such as `ncly-video-convert`.
Omit `name` for a whole-domain repository.
Both use the SDK test kit and the same update recipe.
The kit runs manifest examples with scratch fixtures and checks each answer.
It uses dry runs where available and prints skip reasons in plain `just check` output.
`just check` also runs the [analyzers](north-star/contract/analyzers.md) of the pinned SDK, such as the refusal of two writers that share the output of one child.
The kit, `just signoff`, `just release`, and `just acceptance` run in [owned runs](north-star/contract/owned-runs.md), without settings of the caller such as `NCLY_CONFIG`.
`just verify-models` checks the TLA+ models of `verification/tlc.json` with a pinned TLC, whose SHA-256 it checks before Java starts. `just check` reads only their [record](north-star/contract/formal-models.md), with no Java and no network.
`just update VERSION` runs the target version's updater.
It removes the caller's `GIT_*` settings from update programs, including Copier's Git calls, so a hook cannot redirect the update to another repository.
Older repositories use the bootstrap in [Update a provider](north-star/contract/provider-repository.md#update-a-provider).
Further work lives in [docs hub](backlog/XT-104-docs-hub.md), [Canadian French](backlog/COR-102-canadian-french.md),
[Markdown view](backlog/XT-103-markdown-view.md), and [video and image jobs](backlog/XT-602-video-image-jobs.md).

In a terminal, a form asks a human for each missing value. Scripts and agents set `NCLY_NO_INPUT=1` to prevent questions, including in a pseudo-terminal, and use `--json` or `NCLY_JSON=1` for machine output. Commands group actions by domain, such as `ncly transcript run youtube`.

## Provider template

The provider template creates the repository of a provider outside Nicely, with its tests and recipes. Its `AGENTS.md` explains how to add a first command, remove the example, and release a version. Its `nicely-provider-template` skill builds each command in rounds, until `just finish` passes. `just finish` reads the intake and the reviews only in the typed records `intake.toml` and `review.toml`. A provider of an older template adopts `just finish` through `just update`, and its first build starts after the update commit. Its `just check` counts the rules of its rule index that wait for a check. Its `spec.md` declares each command that writes a user file. The test kit proves that a dry run predicts its run, and on Linux, a run without a hard link. Each acceptance case reads the output with a reader that is not the wrapped program, and its bad variant must fail. Its `README.md` tells a user how to install a release.

The template's documentation links use its selected revision.
The bundled `nicely-providers` skill links to the running release's documentation, or `main` for a development build.

## Provider checks

Provider manifests declare errors and warnings with optional command scopes, execution modes, and coverage exemptions linked to issues.
`provider.Check` rejects invalid scopes with TOML line and column positions.
The [test kit](north-star/contract/test-kit.md#declared-codes) requires each declared code in every selected command and mode.
It lists coverage exemptions for the UAT report.
Accepted privacy limits use [a declared case](north-star/contract/acceptance-cases.md#accepted-privacy-limits), with `reads -case '<case>' -limit <id>` and an independent reader.

## Cancellation

The host force-stops resistant descendants after 13 seconds, with a nominal two-second reservation for handler cleanup.
Force-stop and exit overhead use part of that reservation. Cleanup children can be force-stopped too.
An unfinished handler stops at the 15-second deadline and can leave private staging behind.
The signal answer then omits the handler's result data.
[Cancellation](north-star/contract/programs-that-ncly-runs/cancellation.md) gives the rules.

## Bundled skills

The bundled `nicely` skill teaches only what this release can do: find a command with `ncly describe`, dry-run it when it writes or bills, check the machine with `ncly doctor` when a problem has no explanation, and act on the stable `code` of each error and on the exit code, which says who acts. When the hint names a command that runs as is, `next` holds that command as words. An agent reads it before every call, so it stays short and names three bundled skills to read when needed. `nicely-auth` covers keys and grants, which stay with the human. `nicely-runs` teaches [run IDs](north-star/contract/run-ids.md) that the caller chooses, the inspection of a run with `ncly run list` and `ncly run view`, and the verified replay of a completed call. An uncertain paid result never permits an automatic second charge. [Explicit resume](backlog/COR-621-resume-sdk.md#later) waits for a workflow that needs it. `nicely-providers` teaches how to install, build, and remove a provider. It also tells an agent how to install a missing program: it asks you once, then runs each install command that needs no sudo. `nicely-provider` teaches an agent in this repository to distill a CLI or an HTTP API into a provider. Each provider ships a skill for its own commands, which `ncly skill list` lists. The [agent contract](north-star/contract.md) defines the fields and recovery rules.
