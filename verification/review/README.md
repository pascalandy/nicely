# Review verdicts model

`Review.tla` models how the review test of `providers/skill` decides the verdict of one entry: a check of `review.md`, or a title of `reviewCases` or `reviewExempt`.
It asks one question: can an entry pass without its proof, or can a command of the review run before the test vets it?

`Moves` is the table `checkMoves` of [review_verdict_test.go](../../providers/skill/review_verdict_test.go), row for row.
`TestCheckMovesAreTheModel` fails when the two differ, so a change of the table needs a change of the model, and `just verify-models` again.

`just verify-models` checks two configurations, as [verification/tlc.json](../tlc.json) lists them:

- `ReviewCurrent` must explore every entry with no violation
- `ReviewPreFix` is the review test of 220d9be9, which ran each command of a check through `bash -c`, and it must violate `NoUnvettedRun`

`review.md` is a document. At 220d9be9, an edit of it could run any shell code in CI, through the test.
TLC finds that trace in four states: the start, a check that runs a command, its case, and a search that runs.

## Code mapping

| Model | Code of `providers/skill` |
|---|---|
| `Moves`, `Take` | `checkMoves`, `nextCheck`, and `reviewInput.prove` of `review_verdict_test.go` |
| `phase` | `verdict.at` |
| `runsCommand` | `reviewCommand` finds a command in the check of that title |
| `hasCase`, `hasExemption`, `hasReason` | `reviewCases` and `reviewExempt` of `review_test.go` |
| `searchOnly` | `vetSearch` of `review_search_test.go` accepts each rg or awk command |
| `found`, `lookalike` | The output holds each part of `must`, or a part of `mustNot` |
| `ran` | `search.run`, which only the phase `searching` calls |

## Rules

- `NoUnvettedRun`: a search runs only when each command of its check is a read-only search
- `PassNeedsProof`: an entry passes only with one of these proofs:
  - no command, no case, and no exemption
  - an exemption with its reason, and no case
  - a case whose vetted searches found each planted defect and no look-alike line
- `NoStrayPasses`: a case or an exemption that names no check that runs a command fails
- `TypeOK`: the domains of the variables

`TestReviewTakesEachMove` of [review_moves_test.go](../../providers/skill/review_moves_test.go) builds one entry for each path of the table, runs `proveReview` on it, and checks where it ends.
`TestVetSearchRunsOnlyAReadOnlySearch` checks the words that `vetSearch` gives rg and awk, and the shell syntax that it refuses.

## Bounds and limits

The model has one entry at a time, because the verdict of an entry reads no other entry.
It leaves out how `vetSearch` reads the words of a command, and what rg and awk print: the tests of `providers/skill` prove them.
