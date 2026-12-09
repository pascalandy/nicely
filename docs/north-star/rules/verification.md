# Verification runs

This part of the [core rule index](README.md) holds rules for isolation of verification runs, for recorded author and reviewer identities, and for the provider review.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| V01 | Linux Verify uses one private D-Bus session and unlocked keyring across its steps. Missing prerequisites fail by name. Cleanup, missing owned state, or a six-hour lifetime ends the session. A normal stop records exit 0 without a shell diagnostic | [Verify skill][verify] | [Real CLI test][test], [lifecycle test][lifetime-test], [session helper][helper], [wrapper][wrapper], [cleanup][cleanup]. Partial: macOS keeps its existing login-keychain path |
| V02 | A future enforced build binds each author and a completed different root reviewer session to exact commits, using harness-captured IDs | [D069][sessions] | Prose on purpose: this decision specifies the design; #451 implements production enforcement after refinement. The [scratch proof][session-proof] is evidence of capture only |
| V03 | Each search of the provider review reports its planted defect and passes the look-alike line beside it. A new check that runs a command brings its planted defect | [Provider review][review] | [Review test][review-test], [review verdicts model][review-model], partial: a check that only reads, and the commands of Coverage |
| V04 | The review test runs no shell, so an edit of review.md cannot run code in CI. It runs rg with -n, -i, -o, -l, and --glob, or an awk program of approvedAwk. Then it can sort the lines with sort -u. Each path stays in the planted checkout | [review_search_test.go][review-search] | [Review search test][review-moves], [review verdicts model][review-model] |

[sessions]: ../decisions/D069-recorded-sessions.md
[session-proof]: ../decisions/D069/proof.md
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
