---
status: accepted
---

# D073 Keep each provider in the Nicely repository

## Context

An extension repository carries its own recipes, records, and CI.
`ncly-video-convert` took 45 commits for a handler of 569 lines of Go, in `convert.go` and `extension.go`.
One repository lets a change to the SDK and to its providers land in one pull request, the reason of [D041](D041-first-party-extensions.md).
The two pilots try the skill on a CLI and on an HTTP API, the two kinds of tool of [D074](D074-distillation-scope.md).

## Decision

Decided 2026-12-05.
Revised 2026-12-06 by [D076](D076-rename-before-pilot.md), which brings the rename before the first pilot.
Revised 2026-12-09 by [D083](D083-official-and-custom-providers.md): the rule holds for official providers, and a custom provider lives in the config folder.
An agent proposed it with the other decisions of that day, and Pascal kept it.
Each provider lives in the Nicely repository under `providers/<name>/`, as Alchemy keeps each package under `packages/<p>` of one repository.
A new `nicely-provider` skill distills each one.

Two pilots come first, in this order:

1. `media-library-cleaner`, a TypeScript CLI on Effect
2. The Jellyfin HTTP API, limited to the operations that `media-library-cleaner` calls

After the pilots, providers come in order of how widely their tool is used, most-used first by the Pareto rule.
The aim is the mission test: a user who knows no tool says "use Nicely to convert my video", and it works.

**Revises.** [D041](D041-first-party-extensions.md): first-party code moves from `extensions/<name>/` to `providers/<name>/` with the contract change of [D070](D070-provider.md).
[D062](D062-copier-template.md): the template of an extension repository retires after the two pilots.

**Rejected.** Removal of the template before two providers prove the new path, which would leave no tested way to build one.

[D077](D077-grade-the-chosen-wave.md) revises the first skill and its operation index.

## Consequences

The model of one repository per extension retires only after both pilots succeed with the `nicely-provider` skill.
Its parts retire with it: `copier.yml`, `template/`, the `nicely-extension` skill, and the parts of `sdk/extensionrepo` that Nicely's own recipes and `sdk/extensiontest` do not use.
Until then, the template keeps working, and existing extension repositories keep their releases.
