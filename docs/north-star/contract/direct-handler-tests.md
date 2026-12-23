# Direct handler tests

These helpers run a provider's Go handler directly, without building a process.
Use [Scenario commands](scenario-commands.md) for process exits, real CLI dispatch, and scenario coverage.

## Refuses

`providertest.Refuses(t, p, call, want, paths...)` checks a handler with empty stdin in JSON mode.
It runs the handler with `--dry-run` first, then without it.
Supply a validated call without `dry-run` and the expected `contract.Verdict`.
Use isolated fixtures and fake dependencies.
The registry checks every returned error, item error, and warning before deciding the verdict.
Both calls must return the expected leading error and exit with no effect or change to protected paths.

## Cancels

`providertest.Cancels(t, registry, cancelCase, run)` checks portable `SIGINT` and `SIGTERM` cancellation in Go tests.
It runs `run` against a real cancellable context and waits for the test's startup marker with at most ten checks.
Once started, it cancels the context with `runner.SignalCause` and waits for `run` to return.
It checks the returned verdict through `registry` and verifies that every protected path stays unchanged.
It relies only on `os.Stat` and timers, so it behaves the same on Linux and macOS without FIFOs or socket deadlines.

## ConfirmCases

`providertest.ConfirmCases(t, locales)` gives the answers to test on a provider's own confirmation, in English and in each translation that the SDK ships.
Each case holds a printer for its language, the typed answer, the choices that the question shows, and whether the answer confirms.
`y` and `yes` confirm in every language, beside the local answers. Another word and an empty line refuse.
