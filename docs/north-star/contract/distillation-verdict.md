# Distillation verdict

When does an official provider satisfy its technical contract?
The verdict combines the [frozen selection](distillation-records.md#selection), isolated compilation, real-tool assertions, registrations, and cleanup.
These checks belong to the repository. They leave user run records unchanged.
Review workflows, model choices, and review rounds stay with the user or harness, outside Nicely.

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
| `verifying` | Run `just distill verify` for real-tool proofs, registrations, and cleanup | `ready` |
| `ready` | Report the verdict without installation or publication | No further action |
| `blocked` | Name the obstacle, the responsible actor, and the fix when no independent work remains | Recompute after the fix |
| `stopped` | Report an explicit stop | No further action |

For qpdf, select `inspect-page-count` and check a known PDF.
A missing fixture blocks the job. When its owner restores the PDF, the job returns to `implemented`.
A fresh passing assertion moves it to `tested`.

## Live evidence

[Live evidence](distillation-verdict/live-evidence.md) defines the required receipts and their reuse.

## Final result

`just distill verify <tool> --workspace <dir>` returns exit 0 only for `ready`.
In one command it builds the provider in isolation, executes every assertion against the real upstream tool, checks target cleanup, and validates candidate records.
Use `just distill verify --offline <tool|--all>` to check provider records and registrations offline without running external tools.

Verification checks `records/progress.toml`, the candidate progress in the tested commit, and the complete report identified by `live-report.sha256`.
It reads the candidate selection, fingerprint, inventory, and sources from that commit and validates them offline.
Delivered candidate records and sources must be regular files in plain folders, with no symlink or nested repository on their path.
The candidate selection fingerprint must match the workspace selection fingerprint.
Both records must pass the frozen selection, wave, and selected tool version checks.
Each selected job must have the same status in both records. A missing or differing candidate row prevents `ready`.
A failed execution clears the report pointer while keeping earlier evidence for diagnosis.
Every selected job through the requested wave must have current passing evidence, including internal jobs and earlier waves.
The provider must route every tool call through its `client/` package.
The tool graph and `use-nicely` must include the provider's registrations, and `target/` must be empty.

Each refusal identifies the unmet condition and the next action.
Repeated checks of unchanged inputs preserve the verdict and evidence.
Delivery requires [separate grants](distillation-attempts.md#independent-grants).
Reviewers chosen by the user may follow the [review checklist](../../../.agents/skills/distill-a-provider/review.md) on the verified commit.
