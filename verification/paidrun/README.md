# Paid run model

`PaidRun.tla` models the paid step `codex` of `ncly agent run` under one run ID.
[The agent spec](../../extensions/agent/spec.md#records-and-replay) defines its records, its replay, and its stops.
It asks two questions.
Can two calls with one run ID pay twice?
Can a signal throw away an answer that Codex finished?

`just verify-models` checks three configurations, as [verification/tlc.json](../tlc.json) lists them:

- `Current` is the current code with failed writes, and it must explore every state with no violation
- `PreFix` is the code at a11788bc, before the fix of `launch`, and it must violate `FinishedWorkKept`
- `Safety` is the code before the fix with failed writes, and it must explore every state with no violation of the paid rules

## The trace

`PreFix` fails in eight states.
The call writes the record, persists the intent, and starts Codex.
A signal reaches `ncly` while Codex runs, and Codex still exits 0 with its answer.
At a11788bc, `launch` tests `result.Signal` before the exit code and the answer file.
So the step and the run end `unknown`, and the temporary folder with the answer goes.
The same holds for a signal within the 25 ms of `signalSettle` after the exit.

## Code mapping

| Model | Code |
|---|---|
| `Open`, `ReleaseAfterReplay` | `Store.Open`, `decide`, and `run.Close` in `extensions/agent/execute.go` |
| `Write1` | `pick`, then `run.Create` or `run.Again` |
| `Begin` | `run.Begin`, then `unsaved()` when it fails |
| `StartFails`, `Start` | `launch` and `runner.Run`, with `started` false or true |
| `CodexExits` | The stub or the real Codex exits 0 with an answer file, or ends without one |
| `Verdict` | The order of the cases of `launch`, after `runner.Run` returns |
| `Publish` | `run.Publish` of `answer.txt`, then `run.Complete`, else `run.End` |
| `Signal`, `Crash` | Ctrl-C or SIGTERM ends the context. SIGKILL ends the process |
| `Fix` | FALSE is `launch` at a11788bc. TRUE is the current `launch`, which accepts an exit 0 with a non-blank answer before it tests `result.Signal` |

## Bounds and limits

The model has two calls with one run ID.
Each durable write may succeed, fail before its rename, or fail after it.

- `OneLaunch`: at most one paid launch for the run ID
- `SuccessFromRecord`: success comes from a completed record with its answer
- `NoRetryAfterIntent`: exit 75 never follows a persisted intent
- `UnknownUntilVerified`: once Codex started, the step stays unknown until completion
- `FinishedWorkKept`: an answer that Codex finished is saved, unless a write failed
- `TypeOK`: the domains of the variables

It leaves out the timeout, the depth limit, the Codex check, and the dry run.
`verification/runlock` models the lock that the dry run probes.
The record binds the model, not the Go code, so a change of the run needs a review of this mapping.
