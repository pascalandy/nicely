# Runner phases model

`Runner.tla` models how `sdk/runner` ends one program: the phases of `Run` from the start of the program to its result.
It asks one question: can a program end in a way that the contract of `Run` forbids?

`Moves` is the table `moves` of [phases.go](../../sdk/runner/phases.go), row for row.
`TestMovesAreTheModel` fails when the two differ, so a change of the table needs a change of the model, and `just verify-models` again.

`just verify-models` checks two configurations, as [verification/tlc.json](../tlc.json) lists them:

- `RunnerCurrent` must explore every state with no violation
- `RunnerPreFix` is the settle wait at the parent of e08b3e98 (#188), and it must violate `LateEndKeepsResult`

At the parent of e08b3e98, any end of ctx within 25 ms after the exit stopped the program.
So a deadline that passed there turned exit 0 into SIGTERM.
TLC finds that trace in three states: the start, the exit, and a deadline in the settle wait.

## Code mapping

| Model | Code of `sdk/runner` |
|---|---|
| `Moves`, `Take`, `Holds` | `moves`, `next`, and `guard.holds` of `phases.go` |
| `phase` | The phase of the loop of `Run` in `runner.go` |
| `completion`, `limited` | `policyOf`: `Program.Completion`, and `Program.Limit > 0` |
| `ProgramExits` | The goroutine of `cmd.Wait` closes `waited` |
| `CtrlC`, `OtherEnd` | `endOf`: a `SignalCause`, or any other end of ctx |
| `LimitPasses` | The timer of `Program.Limit` |
| `SettleEnds` | `signalSettle` passes in the phase `settling` |
| `CleanupEnds` | `waitCleanup` returns in the phase `stopping` |
| `KillEnds` | `<-waited` after SIGKILL in the phase `killing` |
| `DrainEnds` | `drain` returns in the phase `draining` or `reading` |
| `signal`, `timedOut` | `Result.Signal` and `Result.TimedOut`, which the marks `stops` and `timesOut` set |

## Rules

- `TimeoutKillsAtOnce`: a program that still runs at its limit gets SIGKILL, never Cleanup
- `OneOutcome`: a result never reports both a timeout and a signal
- `StopGetsCleanup`: an end of ctx that stops a program gives it Cleanup, unless it is a completion list
- `CompletionKillsOnStop`: an end of ctx kills a completion list at once
- `LateEndKeepsResult`: a deadline or a cancel after the exit keeps the result of the program
- `LateSignalStops`: a Ctrl-C within the settle wait stops the program
- `SignalNamesItsCause`: the result names the signal that ended ctx, or SIGTERM for another end
- `ReadToLimitOnlyForCompletion`: only a completion list with a limit, and no stop, reads its streams until that limit
- `ReadAfterExit`: the runner reads the streams to their deadline, and returns, only after the exit
- `TypeOK`: the domains of the variables

`TestEveryMoveKeepsTheRulesOfARun` of [phases_test.go](../../sdk/runner/phases_test.go) checks the same rules on each state that the table of the code reaches.
`TestRunTakesEachMove` runs a real program along a path to each move, and checks the result that the path predicts.

## Bounds and limits

The model has one program, one end of ctx, and the four kinds of program that `Completion` and `Limit` make.
It leaves out the descendants, the streams, the start, the clock, and the 15 seconds of Cleanup: the tests of `sdk/runner` prove them.
