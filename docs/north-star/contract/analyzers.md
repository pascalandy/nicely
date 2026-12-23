# Analyzers

This part says which Go analyzers the SDK holds, and how core and a provider repository run them.
[D068](../decisions/D068-verification-map.md) puts these checks at level 2, with core as their owner.

## How they run

The package `sdk/analysis` holds the rules, and its command `nicelyvet` serves them to `go vet -vettool`.
`nicelyvet` only reads the packages that `go vet` gives it, so `go run` of it on a package path fails.

- Core's `just lint` runs them on every package of core and of its fixture providers, through the `tool` line of `go.mod`
- `providerrepo check`, which `just check` of a provider repository calls, runs them after `go vet`

`providerrepo check` builds `nicelyvet` into a scratch folder from the Nicely module that the repository pins.
A provider therefore gets the rules of its pinned version, with no copy of a rule and no change to its recipe.
A new rule reaches a provider after `just update` to the Nicely release that adds it.

A rule reads production files only.
It skips each `_test.go` file, because a test can do on purpose what the rule refuses.

## Rules

| Rule | Refuses | Use instead | Past mistake |
|---|---|---|---|
| `callerenv` | `os.Environ` or `syscall.Environ` in `sdk/providerrepo`, `sdk/providertest`, `sdk/verification`, and their child packages, outside the exact allowed readers below | An [owned run](owned-runs.md) | The parent of 09809608 |
| `catalogtext` | Hardcoded English prose, raw `err.Error()` values reaching human display sinks, and `i18n.OutsideError` on Nicely's own prose errors | `en.toml` with `Printer.T` or `Printer.N`, or `i18n.OutsideError` for outside errors | Uncataloged `UsageError.Detail` and raw `err.Error()` in providers and SDK |
| `sharedstream` | Two different writers for the `Stdout` and `Stderr` of one `exec.Cmd` or `runner.Program` that reach the same destination, unless it is an `*os.File` or `io.Discard` | One writer value for both streams | #564, at b01764a0 |

**callerenv.** Each check that copies the environment of its caller filters it in its own way.
Each new caller setting then needs a fix in each copy, as 17 past corrections did.
The rule reads a call and a function value.
It reads each owned package and every path starting with that package followed by `/`.
A similar prefix such as `sdk/providertestx` is outside its scope.
The allowed readers match the exact package and function; a child package never inherits an allowance.
`providerrepo.NewOwnedRun` builds owned runs.
`providerrepo.updateEnviron` removes `GIT_*` for updates, repository checks, `just contract`, and readiness Git probes.
`providertest/guard.stage` preserves the isolated scenario environment across `exec`.
`providertest/fake.run` prints environment names, never values, for its `env` action.
A provider package is outside these SDK paths.
A program that starts with no `Env` inherits the environment of the caller too, and the rule cannot see that.

**catalogtext.** Hardcoded English prose and unmarked `err.Error()` calls bypass `en.toml`.
They stay untranslated when another locale or `en-XA` is active.
The rule checks `contract.Problem` fields, `sdk/tui` structs and renderers, Cobra descriptions, pflag usage strings, `provider.PrintLine`, human stream writes, and template data.
It exports analysis facts for struct fields and function returns.
Prose or raw `err.Error()` written in a `client` package is caught where a provider displays it.
Passing Nicely's own `errors.New` or `fmt.Errorf` prose into `i18n.OutsideError` is also refused.
Wrapped-tool output matching, `panic`, unshown internal errors, `ncly` command hints, and `cobra.CompDebug*` logs pass.
Maintainer tools (`sdk/providerrepo`, `sdk/providertest`, `sdk/verification`, `sdk/analysis`, `tools`) and `_test.go` files are exempt.
Single lowercase technical words in stream writes or template data stay allowed and are verified with `--lang en-XA`.

**sharedstream.** `os/exec` copies each stream of a child in its own goroutine, unless both fields hold one writer value.
`sdk/runner` does the same.
Two writers that share a `bytes.Buffer` then write it at once, and the buffer can panic, as `just check` did at random in #564.
The rule tracks each child lifetime within one function, checking streams when a child runs, passes to a child call, or returns.
It resets on reassignment, separates shadowed variables, and merges branches by intersection to avoid false positives.
A destination is a variable, a field, or the operand of `&`, given directly or through `io.MultiWriter`.
`*os.File`, `io.Discard`, and `nil` are safe for concurrent use, so they may appear in both.
The rule follows no writer variable, so `w := io.MultiWriter(&b, log)` then `Stdout: w, Stderr: &b` passes.

`sdk/runner` gives `io.Discard` the null device, as it gives `nil`, so no descendant holds a pipe that nobody reads.
The rule `runnerdiscard` of COR-104-T2 refused `io.Discard` until then, and a provider at an older pin still runs it.

## Add a rule

1. Write cases that repeat the past mistake, and see them fail.
2. Add the rule as a package beside `sharedstream`.
3. List the rule in `Analyzers` of `sdk/analysis`.
4. Add a row to the table of [Rules](#rules).
