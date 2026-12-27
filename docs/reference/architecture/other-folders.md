# Other folders

This part of [Architecture](../architecture.md#code-map) says what each folder outside the code map holds.

- `cmd/ncly/`: the entry point. It passes core an explicit list of bundled providers and the keychain backend. When started under a provider's name, it runs that provider
- `internal/markdowntest/`: checks that Markdown readers ignore hidden examples and find the next visible item
- `internal/specdoc/`: reads the tables of the reference docs for the tests that compare code and spec
- `testdata/script/`: core's testscript scenarios. A provider keeps its own in `providers/<name>/testdata/script/`, and the test binary of `cmd/ncly` runs both
- `testdata/providers/hello/`: the Go fixture provider that proves the SDK, laid out as a first-party provider. `./...` skips it, so `just lint` and `just test` name it
- `testdata/providers/keyed/`: the Go fixture whose commands need a key: `keyed fetch` reads it through `Call.Key`, and `keyed relay` passes it to a program through `sdk/wrap`. Only the scenarios install it, so `hello`, which `just verify` installs in every run, declares no key, and doctor passes in a run without one
- `testdata/providers/video-convert/` and `video-subtitle/`: named fixtures for root execution and sibling completion. `testdata/providers/shared/export/` exports their embedded sidecars for verification
- `testdata/providers/standalone/`: the whole-domain fixture repository of the test kit, a separate Go module that tests `sdk/providertest` against `go tool ncly`. Its named-provider counterpart is `testdata/providers/standalone-named/`. `./...` skips both modules, so `just test`, `just lint`, `just fmt-check`, and `just tidy-check` cover both explicitly
- `skills/`: the skills that a user copies into the skills folder of an agent, such as `use-nicely`, which the README points to. `ncly` neither bundles nor reads them
- `copier.yml` and `template/`: the provider template, which creates a provider repository. Its Go files end in `.jinja`, so `./...` never builds them. `just template` renders it with `scripts/template-test.sh` and checks the rendered repository
- `tools/`: a separate module that pins the dev tools and holds the doc checker behind `just status`, `just docs-audit`, and `just test`. Its `check` command selects and executes affected verification for core. It also checks the [rule indexes](../rules/README.md). Its `toolgraph` command checks and shows the [tool graph](../../tool-graph/README.md), and renders its GitHub issues
  - `cmd/distill/records/` parses and validates distillation records offline, without executing a provider or changing its files
  - `cmd/distill/inventory/` maps source items to jobs and effects, checks saved sources, and resolves explicit tool identities
