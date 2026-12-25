# Verification runs

This part of the [core rule index](README.md) holds the verification rules for core.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| V01 | Linux Verify uses one private D-Bus session and unlocked keyring across its steps. Missing prerequisites fail by name. Cleanup, missing owned state, or a six-hour lifetime ends the session. A normal stop records exit 0 without a shell diagnostic | [Verify skill][verify] | [Real CLI test][test], [lifecycle test][lifetime-test], [session helper][helper], [wrapper][wrapper], [cleanup][cleanup]. Partial: macOS keeps its existing login-keychain path |
| V03 | Each search of the provider review reports its planted defect and passes the look-alike line beside it. A new check that runs a command brings its planted defect | [Provider review][review] | [Review test][review-test], [review verdicts model][review-model], partial: a check that only reads, and the commands of Coverage |
| V04 | The review test runs no shell, so an edit of review.md cannot run code in CI. It runs rg with -n, -i, -o, -l, and --glob, or an awk program of approvedAwk. Then it can sort the lines with sort -u. Each path stays in the planted checkout | [review_search_test.go][review-search] | [Review search test][review-moves], [review verdicts model][review-model] |
| V05 | Epic closure requires full local and CI proof on its closing PR head | [Close an epic](verification.md#close-an-epic) | [CI](../../../.github/workflows/check.yml). Partial: PO checks local evidence and existing SDLC closure conditions |
| V06 | `distill verify` requires regular candidate records and sources, validates progress against the selection and tool version, and compares statuses | [Distillation verdict](../contract/distillation-verdict.md#final-result) | [Finish](../../../tools/cmd/distill/finish/progress.go), [finish test](../../../tools/cmd/distill/finish/finish_test.go), [check](../../../tools/cmd/distill/check.go), [check test](../../../tools/cmd/distill/check_test.go) |
| V07 | CI skips the checks of a commit only on a positive proof that names the needed tier and base. `main` never accepts the affected tier | [D016](../decisions/D016-local-ci.md) | [check-proof.sh](../../../scripts/check-proof.sh), [its test](../../../scripts/check-proof-test.sh) |
| V08 | The CI job `check` passes only when each job that the plan chose passed, and each other job was skipped. The parts of the full tier hold each check once | [D016](../decisions/D016-local-ci.md#split-the-full-tier-into-jobs) | [check-verdict.sh](../../../scripts/check-verdict.sh), [its test](../../../scripts/check-jobs-test.sh) |

[verify]: ../../../.agents/skills/verify-nicely/SKILL.md
[test]: ../../../cmd/ncly/keyring_linux_test.go
[lifetime-test]: ../../../cmd/ncly/keyring_lifecycle_linux_test.go
[helper]: ../../../.agents/skills/verify-nicely/scripts/keyring.sh
[wrapper]: ../../../.agents/skills/verify-nicely/scripts/verify.sh
[cleanup]: ../../../.agents/skills/verify-nicely/scripts/cleanup.sh
[review]: ../../../.agents/skills/distill-a-provider/review.md
[review-test]: ../../../providers/skill/review_test.go
[review-search]: ../../../providers/skill/review_search_test.go
[review-moves]: ../../../providers/skill/review_moves_test.go
[review-model]: ../../../verification/review/README.md

## Choose a check tier

`just check` and `just check-fast` execute affected builds, formatting, both Go lint mechanisms, tests, changed-content security, and limits.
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
These paths are Markdown under `docs/`, Markdown and JSON under `plan/`, exact `README.md`, and provider specs.
Provider specs match `providers/*/spec.md` and `providers/*/spec/*.md`.
Contract Markdown also selects uncached assertions in `internal/cli`, `sdk/contract`, and `providers/skill`.
Exact architecture and core-spec Markdown select uncached `internal/cli` assertions.
Documentation assertions skip separate build, format, lint, and vet phases. A Go demand restores those phases.
Plan JSON admission preserves existing policy. It adds no syntax or semantic validator, and limits skips `plan/`.
Changes to provider progress, inventory, selection or the selection digest run the [offline record tests](../contract/distillation-records.md#offline-validation) without caching.
Full checks run the same tests for the complete catalog.
Go impact on shared packages, providers with scenarios, or standalone fixtures selects every covered Go package within the affected phases.
Deleted Go paths with surviving package ownership also select documentation readers for link checks.
A provider's manifest, intake, live plan, catalogs, skill and saved sources select its package, the catalog rules and the tools tests.
A `.gitattributes` file that git lists in the working tree selects full checks in any folder, because it changes how git reads other files.
Test data under a provider selects the Go package of its folder, with the same readers.
The tool graph and the tool guide select the tools tests, which hold the offline record tests.
A provider file without that Go package selects full checks.
Other unknown inputs, embedded assets, skills, template files, configuration, and checker edits select full checks.
Missing required owners select full checks.
Discovery errors and modules outside full-tier coverage fail the command.
Pure Go tests keep Go's test cache.
Selected tools, standalone, `cmd/ncly`, and `sdk/providertest` tests run uncached because they read external inputs.
Live provider tests run uncached when `NCLY_TEST_TARGET` selects external binaries.
The checker keeps standard Go and golangci caches. It stores no passing-result cache.

Pre-commit formats staged Go files, scans the index for secrets, checks limits, then runs `just check --phase code`.
Pre-push runs `just test-fast` with the same selector and a fresh Git input union.
Documentation assertions selected as `tests_only` wait for pre-push. Mixed Go targets retain their code checks at pre-commit.
Pre-commit provides Go-focused feedback. Bash checks, Python checks, and exhaustive verification require `just check-full`.
The staged secret scan and limits still check the hook's index, including temporary indexes.
Workspace feedback does not certify staged bytes.
Root signoff still resolves and checks one SHA in its existing isolated checkout.
Signoff and stack checks ignore a caller's measurement base override.

`just check-full` runs every original check and nested suite, including documentation changes.
It runs each Go package once, through the parts of `just test`: `test-go`, `race`, `test-kit`, `test-tools`, and `test-shell`.
`race` holds `sdk`, `internal`, and the packages whose code starts goroutines. `test-kit` holds `sdk/providertest` alone, because its parallel cases load every core. The race detector is their only run.
`--part <name>` runs one part, as a job of CI does, and `bash scripts/check.sh --parts` lists them.
[test-parts-test.sh](../../../scripts/test-parts-test.sh) fails when a package runs twice or never, or when `just check-full` drops a part.
Main, release rehearsal, and macOS release verification select this tier explicitly.
Ordinary PR CI selects the affected tier, with full fallback when ownership is uncertain.
CI reuses the proof of a commit as [D016](../decisions/D016-local-ci.md#reuse-the-proof-of-a-commit) says, so `main` skips a commit that a pull request proved in the full tier.
CI checks the immutable PR head against the immutable event base. Benchmark base overrides never enter CI.
Scope reports integration prerequisites separately from the check tier.
Broad Go and documentation consumers retain the full tool setup. Only the proven qpdf leaf graph skips that setup.

## Close an epic

1. Apply `epic-close` to the designated closing PR. That label always starts a full run in CI, also on a commit that is already green.
2. Run `just check-full --keep-going` locally at that PR's current head. Require exit 0.
3. Require successful full-tier CI on that exact head SHA before merging the closing PR.
4. Complete the existing SDLC closure guard, including task outcomes, QA verdict chains, findings, and PM waivers.
5. Mark the epic complete only after those conditions pass.

The PO owns this transition. Final QA alone does not close the epic.
A new push invalidates earlier proof. Repeat local full checks and require full CI for the new head.
A later successful main run cannot replace the closing PR's required proof.
The label requests full checks. It does not certify epic completion.
