# Run lock model

`RunLock.tla` models the run lock of one run ID, as [Record format](../../docs/north-star/contract/record-format.md) and [Run IDs](../../docs/north-star/contract/run-ids.md) define it.
It asks two questions.
Can a probe make another caller see an execution that does not exist?
Does a dry run refuse an unreadable lock with the code of execution?

`just verify-models` checks four configurations, as [verification/tlc.json](../tlc.json) lists them:

- `PreFix` is the code at a11788bc, before the fix of `platform.Held`, and it must violate `BusyMeansExecution`
- `Unreadable` is the current code with a lock file of mode 000, and it must violate `SameRefusal`
- `Current` is the current code, and it must explore every state with no violation of an invariant but `SameRefusal`
- `Fixed` is the proposed fix of `Unreadable`, and it must explore every state with no violation

## The traces

`PreFix` fails in five states.
A dry run takes its probe, and the probe holds `LOCK_EX`.
Then `ncly run view` probes the same lock, fails to take it, and reports `"active":true`.
No execution holds the run.
A dry run that probes during another probe answers `TEMPORARY` the same way.

`Unreadable` fails in three states.
The lock file exists with mode 000.
Execution answers `RUNTIME`, because its open with `O_RDWR|O_CREATE` fails.
The dry run answers `RESUME_UNSAFE`, because its read-only open fails.

## Code mapping

| Model | Code |
|---|---|
| `ExecOpen`, `ExecAcquire`, `ExecGiveUp` | `platform.Lock` in `sdk/platform/file.go`, through `Store.Open` in `sdk/record/record.go` |
| `ExecEnd` | `Run.Close`, or the end of the process, which releases the lock |
| `ProbeOpen`, `ProbeTry`, `ProbeRelease` | `platform.Held` in `sdk/platform/file.go`, through `Store.Active` |
| `DryRuns` | `dryRun` of `extensions/transcript/transcript.go` and of `extensions/agent/agent.go` |
| `Views` | `ncly run view` and `ncly run list` in `internal/cli/run.go` |
| `sawExec` | A ghost variable: an execution held the run when the probe failed |
| `FixProbe` | FALSE is `platform.Held` at a11788bc, which tries an exclusive lock without waiting. TRUE is the current `Held`, which tries a shared lock without waiting |
| `FixUnreadable` | FALSE is the current dry run. TRUE is the proposed fix: a dry run refuses an unreadable lock as execution does |

## Bounds and limits

`PreFix` and `Unreadable` have one execution, one dry run, and one view.
`Current` and `Fixed` have two executions, two dry runs, and one view.

- `ExecMutex`: one execution at a time
- `BusyMeansExecution`: a busy answer means that an execution held the run
- `SameRefusal`: a dry run and an execution refuse an unreadable lock with one code
- `TypeOK`: the domains of the variables

A probe holds the lock for microseconds, far below the wait of 250 ms.
So the model lets an execution give up only while another execution holds the run.
It leaves out the record that the lock guards, which `verification/paidrun` models.
The record binds the model, not the Go code, so a change of the lock needs a review of this mapping.
