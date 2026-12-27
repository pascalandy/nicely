# Direct handler tests

These helpers run a provider's Go handler directly, without building a process.
Use [Scenario commands](scenario-commands.md) for process exits, real CLI dispatch, and scenario coverage.

## Refuses

`providertest.Refuses(t, p, call, want, paths...)` checks a handler with empty stdin in JSON mode.
It runs the handler with `--dry-run` first, then without it.
Supply a validated call without `dry-run` and the expected `contract.Verdict`.
Use isolated fixtures and fake dependencies.
The kit binds programs from the command manifest before running a direct handler.
Only the SDK can bind programs, and the call receives only those in `requires.bins` for its own command.
The registry checks every returned error, item error, and warning before deciding the verdict.
Both calls must return the expected leading error and exit with no effect or change to protected paths.

## Cancels

`providertest.Cancels(t, registry, cancelCase, run)` checks portable `SIGINT` and `SIGTERM` cancellation in Go tests.
It runs `run` against a real cancellable context and waits for the test's startup marker with at most ten checks.
Once started, it cancels the context with `runner.SignalCause` and waits for `run` to return.
It checks the returned verdict through `registry` and verifies that every protected path stays unchanged.
It relies only on `os.Stat` and timers, so it behaves the same on Linux and macOS without FIFOs or socket deadlines.

## Competing writers

Use `providertest.CompetingWriter(t, p, command, filename, setup)` for commands that publish one file.
Only suites supplying a final `providertest.WriterCodes{Create: ..., Force: ...}` also test the first child, including version probes.
FFmpeg, HandBrake, MPV, QPDF, AutoEditor and Editly supply those codes. Other suites have known first-child failures pending migration.
These fields require the expected conflict code without and with force.
Give a base filename with the required extension.
For each case, setup installs a successful fake and returns a fresh call for the supplied output path.
Insert the supplied shell fragment before the fake does its work.
The kit checks that an undisturbed forced replacement succeeds.
It also runs the linked output checks below.
It then creates the destination during work, with and without force.
It also edits an existing destination in place, preserving size and modification time.
Each disturbed run must fail, keep the other writer's bytes and leave no staging files beside the destination.

## Damaged files

Use `providertest.DamagedFile` with a complete fixture and a fresh handler call for each variant.
Pass the supplied bytes as input or as the complete output of a fake that exits successfully.
The intact case must succeed.
The kit tests empty data, two cuts and trailing junk.
For each rejected variant, the call must fail and keep the protected paths unchanged.
Supply a refusal verdict to require the same refusal during preparation and execution.
For formats that permit empty files, trailing bytes or partial data, give a reason for each exception.
The corresponding variant must then succeed.

## First-party coverage

Use `writer_guard_test.go`, `damage_guard_test.go` or `linked_guard_test.go`.
Declare cases directly in `TestWriterGuard`, `TestDamageGuard` or `TestLinkedGuard` with the literal command path.
The repository checks runnable commands with user writes, undeclared effects, or file operands.
A guard file that contains a skip or an exit covers nothing.
A guard function that contains its own `return`, `break`, `continue` or `goto` covers nothing either.
The manifest has no file type, so `tools/cmd/plan/file_operands_test.go` lists reviewed operand names.
A name that is missing from its lists fails the test until you say whether it names a file.
The baseline lists exact commands that still need fixtures.
Missing and obsolete entries fail the test.
`just limits` compares the baseline with the base revision.
It refuses a new command, and a command whose case the change removed.
In the baseline, `writer` needs an isolated destination and fake tool.
An `input` needs a complete fixture and a decision about which variants its format permits.

## Linked output folders

Use `providertest.LinkedOutput` for a command that creates a file in a supplied folder.
The kit tries a plain folder and a symlink followed by `..`.
The lexical parent is read-only and holds a file with the same name.
Append the filename without cleaning the path.
The dry run must leave both folders unchanged.
The run must create the named file in the physical parent and leave the lexical parent unchanged.

## Creation permissions

Use `providertest.PrivateOutput(t, p, command, call, path)` with an absent file or tree.
The run must succeed under umask 077 and create that output.
Every file and folder in it must exclude group and other permissions.
Use a serial test because the process shares one umask.
Declare the case in `TestPrivateGuard` in `private_guard_test.go`.

## Required results

Use `providertest.RequiresAll` when a successful program must return one result for each requested item.
Pass the complete list of results and a setup function that installs a fresh fake.
Keep the request fixed and return only the supplied results from the fake.
The complete list must succeed.
The kit omits each result in turn, then all results.
Each incomplete run must fail without changing protected paths.
Declare the case directly in `TestResultsGuard` in `results_guard_test.go`.

## Program diagnostics

Use `providertest.Diagnostic` with a known diagnostic and its expected verdict.
Setup installs a failing fake that prints the supplied message and returns a fresh file case.
An unknown message must give `RUNTIME`.
The known message must give its declared code and exit, even after an unrelated line.
Each refusal preserves the protected paths.
Declare the case directly in `TestDiagnosticGuard` in `diagnostic_guard_test.go`.
