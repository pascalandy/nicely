# How Nicely works

**English** · [Français (Canada)](../translations/fr-CA/comment-fonctionne-nicely.md) · [Español](../translations/es-419/como-funciona-nicely.md)

Why does Nicely pair a small core with external providers, a shared wire contract, and layered verification?

## Minimal core and additive providers

Nicely follows the spirit of Pi v1: a minimal host that stays domain-free while providers supply user tasks.
Core handles discovery, argument validation, help, shell completion, `describe`, `doctor`, `auth`, and `run`.
Only `skill` compiles into `ncly`, because agents need the bundled `nicely` skills before calling anything else.

External providers are executables named `ncly-<slug>`.
Each one sits beside its manifest (`ncly-<slug>.toml`), its catalogs (`ncly-<slug>.locales/`), and its skill (`ncly-<slug>.skill/`).
Core discovers them in `~/.local/share/nicely/extensions/` and on `PATH`.
Adding a new tool never edits core.
Providers only add commands and never alter how core or another provider behaves.
See [Architecture](../reference/architecture.md) for the full layer diagram and package map.

## One implementation, two faces

Humans and AI agents call the same command paths and get the same results.
In a terminal, a missing required argument opens a short keyboard form and prints the equivalent command after `Next time:`.
In a pipe or with `NCLY_NO_INPUT=1`, the same call exits 2 with `USAGE_INVALID` and a hint showing the full command.
With `--json` or `NCLY_JSON=1`, runnable commands emit one JSON line on stdout or a structured error on stderr.
`--help`, `--version`, and `ncly completion` always emit text.
Agents branch on exit codes, stable error codes, and `next` command arrays rather than prose.

## Provider naming and shared domains

Tool-named providers put the tool slug first, such as `ncly qpdf check` or `ncly ffmpeg convert`.
See [D071](decisions/D071-tool-named-providers.md) for the rationale behind tool-named official providers.
Standalone providers can also share a domain root with a named slug, such as `video convert` (`ncly-video-convert`) and `video subtitle` (`ncly-video-subtitle`).
Shared-domain providers still isolate config tables, doctor components, skills, and key grants by their own slug.
When several distilled tools serve one task, [D084](decisions/D084-task-ladders.md) plans a task ladder in a provider rather than ranking tools in the [tool graph](../tool-graph/README.md).

## Provider template and verification

`copier.yml` and `template/` generate standalone provider repositories pinned to one SDK release.
Those repositories share the same Go SDK test kit (`sdk/providertest`), Go analyzers (`sdk/analysis`), and repository gates (`sdk/providerrepo`).

Three mechanisms keep providers truthful across builds:

- **Dry-run and publication checks.** The test kit runs manifest examples in [owned runs](../reference/contract/owned-runs.md) isolated from caller environment variables. It verifies that dry runs predict real effects and that declared error codes match manifest scopes. See [Test kit](../reference/contract/test-kit.md) and [Acceptance cases](../reference/contract/acceptance-cases.md).
- **Typed finish gate.** Standalone providers record intake and independent reviews in `intake.toml` and `review.toml`. `just finish` rejects open findings or drifted views, and `just update VERSION` updates older repositories cleanly. See [Finish gate](../reference/contract/finish-gate.md) and [Provider repository](../reference/contract/provider-repository.md).
- **Formal models and analyzers.** `just lint` runs custom `nicelyvet` analyzers such as `sharedstream` and `callerenv`. `just verify-models` checks TLA+ models in `verification/tlc.json` with a SHA-256-verified TLC binary, while `just check` reads their committed record offline. See [Analyzers](../reference/contract/analyzers.md) and [Formal models](../reference/contract/formal-models.md).

Official providers inside `providers/` follow the distillation steps in [Add an official provider](../how-to/official-provider.md).
Active roadmap work lives in the [rolling-wave plan](../../plan/01-project.md); deferred ideas live in [Deferred ideas](../reference/ideas.md).
