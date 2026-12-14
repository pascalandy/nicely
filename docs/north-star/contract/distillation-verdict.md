# Distillation verdict

When does an official provider satisfy the original request?
The verdict combines the [frozen selection](distillation-records.md#selection), live results, cleanup, and an independent review of the current revision.
These checks belong to the repository. They leave user run records unchanged.

## Job transitions

Each transition requires the [progress fields](distillation-records.md#progress-and-completion) for its destination.
Reading a row or replaying the same event preserves the result.
Any other change outside this table fails without modifying the record.

| From | To | Required evidence |
|---|---|---|
| New job | `missing` | The inventory identifies its source |
| `missing` | `implemented` | The manifest, handler, and `describe` agree for a command. An internal job names its consumer |
| `implemented` | `tested` | Every required assertion passed against the real tool. No active error remains |
| `missing`, `implemented`, or `tested` | `blocked` | An obstacle prevents the next check. The row names the owner and the redacted cause |
| `blocked` | `missing` | The prerequisite is available again. The capability is absent |
| `blocked` | `implemented` | The prerequisite is available again. The capability exists and needs verification |
| `tested` | `implemented` | A check failed, the behavior changed, or the evidence lost validity |
| `implemented` | `missing` | The command or internal use disappeared |
| `missing` | `out-of-scope` | An allowed exclusion has supporting facts. Removing a selected job also requires a new human decision |
| `out-of-scope` | `missing` | The exclusion no longer applies. A new wave requires an explicit selection |

For example, a job cannot move directly from `missing` to `tested`.
A blocked job retains its place in the selection. Past failures remain in the evidence history.

## Attempt phases

The first unmet prerequisite determines the phase and the next action.
When a check fails, the attempt returns to the earliest affected phase.
An obstacle on one job leaves independent work available.

| Phase | Next action | Normal result |
|---|---|---|
| `intake` | Establish sourced facts, versions, access, the target, and safe experiments | `inventory` |
| `inventory` | Map operations, flags, and examples to jobs and freeze the nonempty selection | `scoped` |
| `scoped` | Start the first selected job whose dependencies are available | `implementing` |
| `implementing` | Complete the typed client, error map, commands, and provider skill | `verifying` |
| `verifying` | Verify live results, expected refusals, registrations, and cleanup | `reviewing` |
| `reviewing` | Obtain independent approval and passing execution checks for the same revision | `ready` |
| `ready` | Report the verdict without installation or publication | No further action |
| `blocked` | Name the obstacle, the responsible actor, and the fix when no independent work remains | Recompute after the fix |
| `stopped` | Report an explicit stop or exhausted budget | A restart respects the same review limit |

For example, intake identifies qpdf and the disposable PDF. The inventory maps page counting to `inspect-page-count`.
The human selects that job. The author implements the command and checks the page count against the known input.
If the fixture is absent, the job becomes `blocked`. The fixture owner supplies it.
The existing command returns to `implemented`. A fresh live assertion must pass before the job becomes `tested`.
The attempt can then complete verification and proceed to review.

## Live evidence

Run `NCLY_DISTILL_LIVE=1 just distill live qpdf --workspace <absolute-path>` from the checkout.
Prepare `live.json` in that workspace with the [qpdf example](../../../tools/cmd/distill/live/qpdf_test.go).
Use the current commit ID, an installed qpdf and the approved jobs.
The runner builds offline and supports only page counts and invalid PDF refusals.
Use `--run <test-filter>` to select tests. Missing assertions still fail the run.
Read the JSON report on stdout and the saved results in `evidence/live/`.

Each receipt records one assertion on the [verified build and owned target](distillation-attempts.md#owned-workspace-and-build).
The following example shows the required facts for one result. Letters stand for full fingerprints and the Git revision.

| Required field | Example | What the field establishes |
|---|---|---|
| Attempt ID | `attempt-a` | The owner of the build and the evidence |
| Target identity | `target-a` | The disposable target that received the call |
| Selection SHA-256 | S | The approved scope |
| Tested revision | R | The source revision under test |
| Provider binary SHA-256 | B | The verified executable that ran |
| Sidecar fingerprints | Manifest M, catalog C, skill K | The exact set of files and each file's SHA-256 |
| Tool and version | `qpdf`, `12.4.2` | The actual upstream program |
| Job ID | `inspect-page-count` | The selected result |
| Test ID | `TestLivePages` | The executed test, including any subtest |
| Assertion ID | `page-count` | The stable identity of the checked effect |
| Input fingerprints | Two-page PDF P | The exact inputs for this assertion |
| Expected result | Count 2, exit 0 | The specific observable outcome |
| Observed result | Count 2, exit 0 | The actual value and exit |
| Assertion status | Passed | The comparison ran and matched |
| Cleanup result | No test files remain | The target check after execution |

Each required variant or parameter has its own assertion ID and outcome.
An expected refusal specifies one error code and exit. The receipt preserves the observed code, exit, and redacted cause.
Receipts omit credentials, private data, and machine paths. The audit retains a reference to the redacted output.

A missing field invalidates the receipt. The diagnostic names the job when known, the field, and the required correction.
For example, an absent assertion ID leaves the job unverified even when the test passed.
The check distinguishes missing evidence, a failed comparison, a wrong target, and stale evidence.
An absent target, a foreign attempt, or an exchanged binary or sidecar prevents credit.

Default tests stay offline. Live tests require `NCLY_DISTILL_LIVE=1`, an available target, and uncached test events.
The [attempt grants](distillation-attempts.md#independent-grants) still limit each action.
An empty filter result or a skipped required test fails an explicit run.
A shared test proves only the jobs whose distinct assertions ran and passed.
Help output, simulations, and line references alone grant no credit.

Moving an assertion preserves its ID. A different behavior requires a new execution.
Reuse requires the same attempt, scope, assertion semantics, relevant inputs, tool version, and verified artifact fingerprints.
The receipt for the new revision identifies the earlier receipt and explains why its result still applies.
Any uncertainty requires a fresh live test. Reuse never transfers a review to a different revision.

## Review events

Use `just distill review <tool> --workspace <dir>` to replay the saved reviews.
Add `--event <file>` to record one JSON [event](../../../tools/cmd/distill/review/review.go) from the trusted coordinator.

[D007](../../../plan/decisions.md#d007-bound-the-review-of-one-distillation-attempt) limits one attempt across restarts.
Each round records the attempt, round number, revision, reviewer session, scope, execution checks, findings, and verdict.
The coordinator neither writes nor reviews the provider.
Each round needs a fresh reviewer who wrote none of the provider and reviewed no earlier round of this attempt.
Self-review and repeated reviewers are invalid.

Round one covers the full request. Each later round covers open findings, corrections, and their effects.
An open `blocker`, an open `should`, or an unexplained [review hit](../../../providers/skill/nicely-provider/review.md) prevents approval.
Any edit after approval, including a wording change, requires another review.
The first clean approval of the current revision suffices.

The following example traces one attempt. Each letter identifies a different revision.

| Round | Review event | Result |
|---|---|---|
| 1 | The reviewer finds a missing refusal test on A | The author adds the test |
| 2 | The reviewer approves B | A later text edit produces C and invalidates approval |
| 3 | The reviewer finds an incorrect example on C | The author corrects it on D. Another review needs authorization |
| 4 | The coordinator authorizes review of the correction on D. The reviewer reports an open `should` | A restart retains four rounds. The author fixes the finding on E |
| 5 | The coordinator separately authorizes review of E. The reviewer approves E | The review requirement passes on E only |

The normal budget covers rounds one through three. Rounds four and five each require a separate extension.
Each extension records the coordinator, attempt, next round, and reason before that round starts.
The reason identifies a documented finding or a correction that needs another check.
An absent, reused, or author-issued extension cannot open a round.
A failed fifth review stops the attempt. An edit after a fifth approval exhausts the budget too.
No event permits a sixth review.

## Final result

`just distill finish <tool>` returns exit 0 only for `ready`.
Every selected job through the requested wave must have current passing evidence, including internal jobs and earlier waves.
The provider must use its client for every tool call.
The tool graph and `use-nicely` must include the provider's registrations.
The target must be clean, and the current revision must pass execution checks and independent review.

Each refusal identifies the unmet condition and the next action.
Repeated checks of unchanged inputs preserve the verdict and evidence.
Delivery requires [separate grants](distillation-attempts.md#independent-grants).
