# Verification runs

This part of the [core rule index](README.md) holds the verification rules for core.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| V01 | Linux Verify uses one private D-Bus session and unlocked keyring across its steps. Missing prerequisites fail by name. Cleanup, missing owned state, or a six-hour lifetime ends the session. A normal stop records exit 0 without a shell diagnostic | [Verify skill][verify] | [Real CLI test][test], [lifecycle test][lifetime-test], [session helper][helper], [wrapper][wrapper], [cleanup][cleanup]. Partial: macOS keeps its existing login-keychain path |
| V03 | Each search of the provider review reports its planted defect and passes the look-alike line beside it. A new check that runs a command brings its planted defect | [Provider review][review] | [Review test][review-test], [review verdicts model][review-model], partial: a check that only reads, and the commands of Coverage |
| V04 | The review test runs no shell, so an edit of review.md cannot run code in CI. It runs rg with -n, -i, -o, -l, and --glob, or an awk program of approvedAwk. Then it can sort the lines with sort -u. Each path stays in the planted checkout | [review_search_test.go][review-search] | [Review search test][review-moves], [review verdicts model][review-model] |
| V05 | Epic closure requires full local and CI proof on its closing PR head | [Close an epic](verification.md#close-an-epic) | [CI](../../../.github/workflows/check.yml). Partial: PO checks local evidence and existing SDLC closure conditions |
| V06 | `distill verify` requires regular candidate records and sources, validates progress against the selection and tool version, and compares statuses | [Distillation verdict](../contract/distillation-verdict.md#final-result) | [Finish](../../../tools/cmd/distill/finish/progress.go), [finish test](../../../tools/cmd/distill/finish/finish_test.go), [check](../../../tools/cmd/distill/check.go), [check test](../../../tools/cmd/distill/check_test.go) |
| V07 | CI skips the checks of a commit only on a positive proof that names the needed tier and base. `main` never accepts the affected tier | [D016](../../explanation/decisions/D016-local-ci.md) | [check-proof.sh](../../../scripts/check-proof.sh), [its test](../../../scripts/check-proof-test.sh) |
| V08 | The CI job `check` passes only when each job that the plan chose passed, and each other job was skipped. The parts of the full tier hold each check once | [D016](../../explanation/decisions/D016-local-ci.md#split-the-full-tier-into-jobs) | [check-verdict.sh](../../../scripts/check-verdict.sh), [its test](../../../scripts/check-jobs-test.sh) |
| V09 | Shared code that changed gets the race detector, the script tests, and the template test in the affected tier too, because `just signoff` uses it | [Check tiers](check-tiers.md#shared-code) | [select.go](../../../tools/cmd/check/select.go), [its test](../../../tools/cmd/check/shared_test.go) |
| V10 | Each full check maps to an affected phase or an explicit full-only check. Both affected code paths check module tidiness | [Check tiers](check-tiers.md#affected-tier) | [Dispatcher](../../../tools/cmd/check/execute.go), [phase tests](../../../tools/cmd/check/phase_test.go), [tier comparison](../../../tools/cmd/check/parts_test.go) |
| V11 | Program names in typed Go declarations and assignments agree with the manifest and proof inventory | [Offline validation](../contract/distillation-records.md#offline-validation) | [Program tests](../../../tools/cmd/distill/programs_test.go), [typed inspection](../../../tools/cmd/distill/testdata/inspect.go), [requirements test](../../../sdk/contract/manifest_requirements_test.go), partial: review dynamic names, reassigned variables, indirect children and code outside the build |
| V12 | Blocked command jobs name a planned command. Implemented and tested jobs name commands that `Manifest.Runs` accepts | [Progress](../contract/distillation-records.md#offline-validation) | [Command jobs](../../../tools/cmd/distill/command_jobs_test.go) |
| V13 | Repository checks share one reader for headings and fences | [Analyzers](../contract/analyzers.md) | [Reader tests](../../../sdk/markdown/markdown_test.go), [visibility cases](../../../internal/markdowntest/check.go), [inventory](../../../tools/cmd/plan/reader_inventory_test.go), [analyzer](../../../sdk/analysis/markdownreader/markdownreader.go) |
| V14 | A changed file selects each observed Go test reader or full checks | [Test readers](check-tiers.md#test-readers) | [Audit](../../../tools/cmd/check/readers.go), [tests](../../../tools/cmd/check/readers_test.go) |
| V15 | Live proofs enforce runtime `AnswerSchema`, privacy-preserving `Equal` digests, `File.SHA256`, format 2 receipts, and trusted-path lookup | [Live plan](../contract/distillation-live.md#runtime-checks-and-receipts) | [Harness](../../../tools/cmd/distill/live/harness.go), [checks](../../../tools/cmd/distill/live/harness_checks.go), [assertions](../../../tools/cmd/distill/live/assertion.go), [events](../../../tools/cmd/distill/live/events.go), [receipt](../../../tools/cmd/distill/live/receipt.go), [programs](../../../tools/cmd/distill/live/programs.go), [schema tests](../../../tools/cmd/distill/live/proof_schema_test.go), [equal tests](../../../tools/cmd/distill/live/equal_harness_test.go), [receipt tests](../../../tools/cmd/distill/live/equal_receipt_test.go), [trusted tests](../../../tools/cmd/distill/live/trusted_test.go) |
| V16 | Intake facts and experiments follow the record format. Saved source paths resolve to regular files | [Intake](../contract/distillation-offline.md#intake) | [Intake check](../../../tools/cmd/distill/records/intake.go), [tests](../../../tools/cmd/distill/records/intake_test.go) |
| V17 | Verify command paths, result fields, safety assertions, evidence and client boundaries. Live checks accept no baseline entries | [Offline checks](../contract/distillation-offline.md) | [Review](../../../tools/cmd/distill/finish/review.go), [finish](../../../tools/cmd/distill/finish/finish.go), [plan](../../../tools/cmd/distill/live/review.go), [tests](../../../tools/cmd/distill/live/review_test.go), [baseline](../../../tools/cmd/distill/baseline.go), [catalog test](../../../tools/cmd/distill/check_test.go) |
| V18 | Skill examples name declared commands or groups. Only runnable commands describe their flags, schemas and error codes | [Skill examples](../contract/distillation-offline.md#skill-examples) | [Skill check](../../../tools/cmd/distill/finish/skill_check.go), [tests](../../../tools/cmd/distill/finish/skill_check_test.go) |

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

[Check tiers](check-tiers.md) says what each check command runs, and when CI selects it.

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
