# Verification runs

This part of the [core rule index](README.md) holds the verification rules for core.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| V01 | Linux Verify uses one private D-Bus session and unlocked keyring across its steps. Missing prerequisites fail by name. Cleanup, missing owned state, or a six-hour lifetime ends the session. A normal stop records exit 0 without a shell diagnostic | [Verify skill][verify] | [Real CLI test][test], [lifecycle test][lifetime-test], [session helper][helper], [wrapper][wrapper], [cleanup][cleanup]. Partial: macOS keeps its existing login-keychain path |
| V03 | Each search of the provider review reports its planted defect and passes the look-alike line beside it. A new check that runs a command brings its planted defect | [Provider review][review] | [Review test][review-test], [review verdicts model][review-model], partial: a check that only reads, and the commands of Coverage |
| V04 | The review test runs no shell, so an edit of review.md cannot run code in CI. It runs rg with -n, -i, -o, -l, and --glob, or an awk program of approvedAwk. Then it can sort the lines with sort -u. Each path stays in the planted checkout | [review_search_test.go][review-search] | [Review search test][review-moves], [review verdicts model][review-model] |
| V05 | Epic closure requires full local and CI proof on its closing PR head | [Close an epic](verification.md#close-an-epic) | [CI](../../../.github/workflows/check.yml). Partial: PO checks local evidence and existing SDLC closure conditions |

[verify]: ../../../.agents/skills/verify-nicely/SKILL.md
[test]: ../../../cmd/ncly/keyring_linux_test.go
[lifetime-test]: ../../../cmd/ncly/keyring_lifecycle_linux_test.go
[helper]: ../../../.agents/skills/verify-nicely/scripts/keyring.sh
[wrapper]: ../../../.agents/skills/verify-nicely/scripts/verify.sh
[cleanup]: ../../../.agents/skills/verify-nicely/scripts/cleanup.sh
[review]: ../../../providers/skill/nicely-provider/review.md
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
`just test-fast` executes only the selected tests. Its full fallback runs `just test`.

The graph includes production, test, and external-test imports across the four module contexts of `justfile`.
Root fixture providers have explicit package patterns because `./...` omits `testdata`.
Unknown packages, non-Go inputs, configuration, shared runtime readers, and provider scenarios select full checks.
Discovery errors and modules outside full-tier coverage fail the command.
Pure Go tests keep Go's test cache. Selected tools and standalone tests run uncached because they read external inputs.
Live qpdf tests run uncached when `NCLY_TEST_TARGET` selects external binaries.
The checker keeps standard Go and golangci caches. It stores no passing-result cache.

Hooks format staged Go files, then check the workspace with the same affected policy.
The staged secret scan and limits still check the hook's index, including temporary indexes.
Workspace feedback does not certify staged bytes.
Root signoff still resolves and checks one SHA in its existing isolated checkout.
Signoff and stack checks ignore a caller's measurement base override.

`just check-full` runs every original check and nested suite, including documentation changes.
Main, release rehearsal, and macOS release verification select this tier explicitly.
Ordinary PR CI selects the affected tier, with full fallback when ownership is uncertain.
CI checks the immutable PR head against the immutable event base. Benchmark base overrides never enter CI.

## Close an epic

1. Apply `epic-close` to the designated closing PR. CI reevaluates the tier after label changes and pushes.
2. Run `just check-full --keep-going` locally at that PR's current head. Require exit 0.
3. Require successful full-tier CI on that exact head SHA before merging the closing PR.
4. Complete the existing SDLC closure guard, including task outcomes, QA verdict chains, findings, and PM waivers.
5. Mark the epic complete only after those conditions pass.

The PO owns this transition. Final QA alone does not close the epic.
A new push invalidates earlier proof. Repeat local full checks and require full CI for the new head.
A later successful main run cannot replace the closing PR's required proof.
The label requests full checks. It does not certify epic completion.
