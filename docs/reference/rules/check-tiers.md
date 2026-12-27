# Check tiers

Which check command runs what, and which tier does CI select?

## Affected tier

`just check` and `just check-fast` execute affected builds, formatting, both Go lint mechanisms, tests, changed-content security, and limits.
Both the whole affected check and its code phase run `go mod tidy -diff` once per selected module, including modules selected only for tests.
Python, release lint, and Gitleaks rule fixtures belong to the full tier. Changes to their scripts or configuration select that tier.
They discover committed, staged, unstaged, deleted, renamed, and untracked paths against the merge base of `origin/main`.
`--base <ref>` overrides `NCLY_CHECK_BASE`, which overrides that default.
`--head <sha>` requires the exact checked-out commit.
`--plan` prints the fresh selection and fallback reasons as JSON.
Each executed phase reports its duration and exit code.
`just check` runs up to three phases concurrently and collects every failure. `--jobs 1` selects serial phases.
`--keep-going` continues after failures. `--jobs N` permits parallel phases with `--keep-going`.
`just test-fast` executes only the selected tests. Unknown inputs run `just test` unless `--full` requests every check.
`just check --phase code` executes affected builds, formatting, both Go lint mechanisms, changed-content security, and limits without tests.
Unknown code inputs build every registered module pattern, then run the original `fmt-check`, `lint`, and `tidy-check` recipes.
This fallback also scans changed content and the committed range, then checks limits against the resolved base.
These fallback phases run serially. Affected phases retain the selected concurrency.
Explicit `--full` overrides both `code` and `test` and runs every original check and nested suite.

The graph includes production, test, and external-test imports across the four module contexts of `justfile`.
Root fixture providers have explicit package patterns because `./...` omits `testdata`.
Known documentation paths add every tools command test to the Go selection.
These paths are Markdown under `docs/`, Markdown and JSON under `plan/`, JSON under `docs/qa/`, exact `README.md`, and provider specs.
Provider specs match `providers/*/spec.md` and `providers/*/spec/*.md`.
Contract Markdown also selects uncached assertions in `internal/cli`, `sdk/contract`, and `providers/skill`.
Exact architecture and core-spec Markdown select uncached `internal/cli` assertions.
Documentation assertions skip separate build, format, lint, and vet phases. A Go demand restores those phases.
Plan JSON admission preserves existing policy. It adds no syntax or semantic validator, and limits skips `plan/`.
A change to provider production Go files selects the uncached distillation tests.
They read program declarations, field assignments, executable lookups and probes, including positional literals, string constants and variables with one constant initializer.
Review names that depend on control flow, indirect calls, reassignment or a different build.
Each inventory exception names the exact provider and program. A provider with no programs can lack an inventory only by explicit exception.
Changes to provider progress, inventory, selection or the selection digest run the [offline record tests](../contract/distillation-records.md#offline-validation) without caching.
Full checks run the same tests for the complete catalog.
Go changes in tools and providers select the plan tests for links. Provider records select those tests too.
Provider Go files and selection records select the finish tests. Provider Go tests also select migration checks.
The provider index selects the bundled skill tests.
Go impact on shared packages, providers with scenarios, or standalone fixtures selects every covered Go package within the affected phases.
Deleted Go paths with surviving package ownership also select documentation readers for link checks.
A provider's manifest, intake, live plan, catalogs, skill and saved sources select its package, the catalog rules and the tools tests.
Tests in subpackages also read those inputs and test data from their parent directory.
Go impact on shared packages, providers with scenarios, or standalone fixtures selects every covered Go package within the affected phases.
Deleted Go paths with surviving package ownership also select documentation readers for link checks.
A provider's manifest, intake, live plan, catalogs, skill and saved sources select its package, the catalog rules and the tools tests.
A `.gitattributes` file that git lists in the working tree selects full checks in any folder, because it changes how git reads other files.
Test data under a provider selects the Go package of its folder, with the same readers.
The tool graph and the tool guide select the tools tests, which hold the offline record tests.
A provider file without that Go package selects full checks.
A scenario of core and a Markdown, TOML, or scenario file of the bundled skill select every Go package and the tools tests.
A Markdown file of `.agents/skills/` selects the tests of `providers/skill` and the tools tests, which read it.
A file that a package of `sdk/` or `internal/` embeds selects that package, as its Go files do.
A Go file for the other system, Linux or macOS, selects its package. `go vet` for that system then reads the package and its importers. The full tier does this for every package, with `just vet-other`.
Other unknown inputs, scripts, template files, configuration, and checker edits select full checks.
Missing required owners select full checks.
Discovery errors and modules outside full-tier coverage fail the command.
Pure Go tests keep Go's test cache.
Selected tools, standalone, `cmd/ncly`, and `sdk/providertest` tests run uncached because they read external inputs.
Live provider tests run uncached when `NCLY_TEST_TARGET` selects external binaries.
The checker keeps standard Go and golangci caches. It stores no passing-result cache.

### Shared code

`just signoff` uses the affected tier, so that tier runs the same tests of shared code as the full tier.
A package that changed, or that imports what changed, runs under the race detector when the full tier races it.
A change of `sdk/`, `internal/`, `cmd/ncly/`, or the code of `providers/skill` also runs `just test-shell`, then `just template`, after the other phases.
The `nicely-providers` skill does too, because the template test reads it. A test file, test data, or a Go file for the other system does not.
Only the whole check does this. `just test-fast` and the hooks do not.
On GitHub, such a change takes the full tier instead, because its parts run at the same time there.

## Hooks and signoff

Pre-commit formats staged Go files, scans the index for secrets, checks limits, then runs `just check --phase code`.
Pre-push runs `just test-fast` with the same selector and a fresh Git input union.
Documentation assertions selected as `tests_only` wait for pre-push. Mixed Go targets retain their code checks at pre-commit.
Pre-commit provides Go-focused feedback. Bash checks, Python checks, and exhaustive verification require `just check-full`.
The staged secret scan and limits still check the hook's index, including temporary indexes.
Workspace feedback does not certify staged bytes.
Root signoff still resolves and checks one SHA in its existing isolated checkout.
Signoff and stack checks ignore a caller's measurement base override.

## Full tier

`just check-full` runs every original check and nested suite, including documentation changes.
It runs each Go package once, through the parts of `just test`: `test-go`, `race`, `test-kit`, `test-tools`, and `test-shell`.
`race` holds `sdk`, `internal`, and the packages whose code starts goroutines. `test-kit` holds `sdk/providertest` alone, because its parallel cases load every core. The race detector is their only run.
`--part <name>` runs one part, as a job of CI does, and `bash scripts/check.sh --parts` lists them.
[test-parts-test.sh](../../../scripts/test-parts-test.sh) fails when a package runs twice or never, or when `just check-full` drops a part.
Main, release rehearsal, and macOS release verification select this tier explicitly.
Ordinary PR CI selects the affected tier, with full fallback when ownership is uncertain.
CI reuses the proof of a commit as [D016](../../explanation/decisions/D016-local-ci.md#reuse-the-proof-of-a-commit) says, so `main` skips a commit that a pull request proved in the full tier.
CI checks the immutable PR head against the immutable event base. Benchmark base overrides never enter CI.
Scope reports integration prerequisites separately from the check tier.
Broad Go and documentation consumers retain the full tool setup. Only the qpdf leaf graph without production changes skips that setup, when its extra readers run only offline tests.

## Test readers

In the full tier, each Go test binary logs files that it opens or checks with stat.
For each tracked input outside that package directory, the affected plan must select the reader or fall back to full checks.
The audit shares Go package discovery across single-file plans.
Go omits child processes and reads before testing starts from this log.
Keep explicit owners for those inputs, directory listings, and files absent on the test host.
