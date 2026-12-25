# Runner models

`Runner.tla` models the phases of one run, and `Tree.tla` models the signals that a stopped run sends to its descendants.

## Phases

`Runner.tla` models how `sdk/runner` ends one program: the phases of `Run` from the start of the program to its result.
It asks one question: can a program end in a way that the contract of `Run` forbids?

`Moves` is the table `moves` of [phases.go](../../sdk/runner/phases.go), row for row.
`TestMovesAreTheModel` fails when the two differ, so a change of the table needs a change of the model, and `just verify-models` again.

`just verify-models` checks two configurations of it, as [verification/tlc.json](../tlc.json) lists them:

- `RunnerCurrent` must explore every state with no violation
- `RunnerPreFix` is the settle wait at the parent of e08b3e98 (#188), and it must violate `LateEndKeepsResult`

At the parent of e08b3e98, any end of ctx within 25 ms after the exit stopped the program.
So a deadline that passed there turned exit 0 into SIGTERM.
TLC finds that trace in three states: the start, the exit, and a deadline in the settle wait.

### Code mapping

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

### Rules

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

### Bounds and limits

The model has one program, one end of ctx, and the four kinds of program that `Completion` and `Limit` make.
It leaves out the streams, the start, the clock, and the 15 seconds of Cleanup: the tests of `sdk/runner` prove them.
`Tree.tla` models the descendants.

## Descendants

`Tree.tla` models the phase `stopping` for a program, its child, and the child of that child.
It asks one question: can the order of the signals cost the program its answer?
The runner reads the process table, then signals one process at a time, so any process may act between two signals.

`just verify-models` checks four configurations of it:

- `TreeCurrent` signals a parent before its children, and must explore every state with no violation
- `TreeLeavesFirst` is the order from cfeb881a to this model, and it must violate `AnswerKept`
- `TreeKilled` is the same order, and it must violate `QuietKill`
- `TreeUntracked` forgets an orphan, as the runner did before cfeb881a, and it must violate `NoSurvivor`

TLC finds the lost answer in five states.
The grandchild and the child get their signal, and the child ends. The program then exits before its own signal.
Issues #676 and #756 record both violations on hosted CI.

### Descendants in the code

| Model | Code of `sdk/runner` |
|---|---|
| `Send` | One turn of the loop of `signalTree` in `cleanup.go` |
| `Order` | `Tree.Live` of `sdk/platform` returns a parent before its children, and `signalTree` keeps that order |
| `Found`, `seen` | The processes that `Tree.Live` returns, and the identities that it retains |
| `Init` | `signalTree` with the signal of ctx |
| `Reserve` | `waitCleanup` spares the direct program and kills its descendants, when `CleanupReserve` is set and the program still runs |
| `Final` | `waitCleanup` and `stopDescendants` kill what still runs |
| `Return` | `stopDescendants` finds no process. The code also gives up one second after the final SIGKILL, which the model leaves out |
| `Answer`, `End`, `Notice`, `Start` | What a program does: answer, end on its signal, exit because its child ended, start a child |

### Rules of the descendants

- `AnswerKept`: the program never exits for the end of a child before it has its own signal
- `QuietKill`: the final SIGKILL never ends a child whose parent still runs and can report it
- `NoSurvivor`: no process that the runner saw still runs when it returns. `Return` waits for that, so only a runner that forgets an orphan breaks this rule

`TestStopSignalsAParentBeforeItsChildren` of [signal_order_test.go](../../sdk/runner/signal_order_test.go) checks the first two rules on real processes.

### Limits of the descendants

The model takes macOS, where an orphan leaves the tree. Linux always reaches it.
A process starts a child only between two rounds, at most twice in a run.
On macOS, a child that the runner never saw outlives a parent that exits, as [Cancellation](../../docs/north-star/contract/programs-that-ncly-runs/cancellation.md) says.
The kill of the reservation may still end a child whose parent reports it, because the program must survive that kill.
The model has no clock, so it does not prove that a handler finishes inside the reservation.
