# Live evidence

Run `just distill verify <tool> --workspace <absolute-path>` from the checkout.
Prepare the [live plan](../distillation-live.md): the cases in the candidate, the run settings in that workspace.
Use the current commit ID, the installed tool and the approved jobs.
The runner builds offline and runs only local commands of that tool.
Use `--run <test-filter>` to run a subset during debugging. A filtered run never returns `ready`.
Read the JSON report on stdout and the saved results in `evidence/live/`.

Each receipt records one assertion on the [verified build and owned target](../distillation-attempts.md#owned-workspace-and-build).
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
| Second programs | `gs`, `10.07.0`, G | The version and SHA-256 of each other program that the inventory names |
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

Default `go test` runs stay offline and require `NCLY_DISTILL_LIVE=1` to contact real tools. `just distill verify` enables live execution explicitly when `--offline` is omitted.
The [attempt grants](../distillation-attempts.md#independent-grants) still limit each action.
An empty filter result or a skipped required test fails an explicit run.
A shared test proves only the jobs whose distinct assertions ran and passed.
Help output, simulations, and line references alone grant no credit.

Moving an assertion preserves its ID. A different behavior requires a new execution.
Reuse requires the same attempt, scope, assertion semantics, relevant inputs, tool version, and verified artifact fingerprints.
The receipt for the new revision identifies the earlier receipt and explains why its result still applies.
Any uncertainty requires a fresh verification run.
