# Cancellation model

`Cancel.tla` models the cleanup of the host after Ctrl-C or SIGTERM.
[Cancellation](../../docs/north-star/contract/programs-that-ncly-runs/cancellation.md) defines its two deadlines.
It asks two questions.
Does the force-stop at 13 seconds reach every descendant?
Does any process of the call run after 15 seconds?

`just verify-models` checks three configurations, as [verification/tlc.json](../tlc.json) lists them:

- `Current` must explore every state with no violation
- `PreFix` is the code at a11788bc, before the fix, and it must violate `ForceStopAt13`
- `NoFinalPass` leaves out the last pass at 15 seconds, and it must violate `BoundAt15`, which proves that this invariant can fail

## The traces

`PreFix` fails in sixteen states.
The extension exits before 13 seconds and leaves a descendant that ignores INT and TERM.
`waitCleanup` runs its pass at 13 seconds only while the extension still runs.
So the descendant keeps running until the last pass at 15 seconds.

`NoFinalPass` fails in eighteen states.
The extension ignores the signal, and the pass at 13 seconds stops the descendant.
Time passes 15 seconds with the host still in cleanup, and the extension still runs.

## Code mapping

| Model | Code of `sdk/runner` |
|---|---|
| `t` | Seconds since `Run` saw the first signal, which sets `cleanupEnds` |
| `ExtExits` | The extension exits before its deadline |
| `Pass13` | `waitCleanup` in `cleanup.go`: SIGKILL to every descendant but the extension at `Cleanup - CleanupReserve` |
| `Pass15` | The pass of `waitCleanup` or `stopDescendants` at `Cleanup`, which `Tick` runs as time leaves 15 seconds |
| `Tick` | One second, whether or not the cleanup ended, up to one second after `Cleanup` |
| `HostEnds` | `stopDescendants` returns once no descendant runs |
| `desc` | A descendant in its own session that ignores INT and TERM |
| `Fix` | FALSE is the code at a11788bc. TRUE is the current code. `stopDescendants` also runs the pass at 13 seconds after the extension exited |
| `FinalPass` | TRUE is the code. FALSE leaves out `Pass15`, as a negative control |

## Bounds and limits

The model counts whole seconds, with one extension and one stubborn descendant.

- `ForceStopAt13`: after 13 seconds, no descendant other than the extension runs
- `BoundAt15`: after 15 seconds, no process of the call runs, whether or not the cleanup ended
- `TypeOK`: the domains of the variables

It leaves out the 25 ms settle after an exit, the drain of 2 seconds, descendants that fork during a pass, and macOS.
The record binds the model, not the Go code, so a change of the cleanup needs a review of this mapping.
