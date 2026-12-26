# Scenarios

This folder holds core's testscript scenarios, as `.txtar` files. A provider keeps its own in `providers/<name>/testdata/script/`, and the test binary of `cmd/ncly` runs both. Prefer a scenario, as D017 decides, and write a unit test only for logic that a scenario cannot reach.

## Write a scenario

1. Name each scenario as the card's **Proves** line does.
2. Reuse the contract coverage of M00, in `docs/milestones/M00-foundation.md`, and add the command's distinct risks.
3. For writing or paid work, check the filesystem effects, the partial results, and retry safety, not just the JSON text.
4. For a recorded operation, add a boundary scenario. The boundary hook kills the process that runs the operation at every step boundary. After each kill, the scenario checks the answer, the record, the files, and the counted calls. Once the operation supports resume, it also checks that a resume never repeats an unknown effect.
5. Run the scenarios by name with `just scenario <name>... [--count N]`. It fails unless each scenario passes N times. A raw `go test -run` pattern can select nothing and still pass.

Done when the scenario fails for the missing behavior. A test of a shared component never replaces the end-to-end proof of the first real command.

## Isolate a scenario

- Put stub executables in `PATH` for harnesses, `uv`, and paid services.
- Use the test keychain and the boundary hook, which live only in the test binary.
- Never let a real wait of the program runner decide a scenario, because a busy machine can outlast it. `NCLY_TEST_STOP_AT=<file>` ends each wait before a force-stop once `$WORK/<file>` exists, and `$WORK/stops` holds the duration that the product asked for. `<file>@<duration>` ends only the waits of that duration, when two runners wait.
- Never give a scenario a short `--timeout` that other work can use up, and never time a command. Prove an exact time in a unit test on the clock of `testing/synctest`, such as `internal/cli/doctor_timeout_test.go`.
- Never let a scenario race a pause of fixed time. `NCLY_TEST_BOUNDARY=pause:<boundary>@<file>` holds the process at that boundary until `$WORK/<file>` exists. The test binaries of `agent` and `transcript` write `signalled` once the handler got a signal. For `agent` and `hello`, `NCLY_TEST_TIMEOUT_AT=<file>` ends the timeout once that file exists. It then writes `expired`.
- Run each command's scenarios once under the pseudo-locale, so text outside the catalog fails a check.

## Scenario commands

The `Cmds` map of `runScripts`, in `cmd/ncly/script_test.go`, lists the commands that the test binary adds. The comment above each one gives its usage.
Check the envelope of a failed report on stdout with `answer stdout report`, never with a `stdout` regex, whose `^` and `$` match one line. `just test` fails on such a regex. A regex may still check the fields of the report after `answer`.
To give a command a terminal, use `exec ttyin`, never the builtin `ttyin -stdin`, which hangs on macOS. See [#162](https://github.com/pascalandy/nicely/issues/162).
