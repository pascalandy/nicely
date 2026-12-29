# Rules of the code

Read the section needed for the current step.

## Code

- Write the provider in Go with `sdk/`, or in TypeScript with Effect v4. A TypeScript provider speaks the same wire contract as a Go one. The first one, the `media-library-cleaner` pilot, brings its SDK and its install path, because `scripts/install.sh` builds only Go
- Keep `sdk/runner` and `sdk/wrap` imports inside `providers/<tool>/client/`. Check required programs there before planning or executing a command
- Use `wrap.Check(ctx, call, program)` to verify prerequisites without requesting keys. Pass `Manifest` on `wrap.Program` when direct handler tests omit `call.Requirement(name)`. Set `Stdout` on `wrap.Program` to stream large outputs directly into staging files without hitting the capture limit
- Check the tool's manual for inherited option environment variables (such as `XZ_OPT` or `XZ_DEFAULTS`). Clear them via `Program.Env` so user shell defaults cannot bypass checks or alter output
- Record those inherited option variables under `[[env_vars]]` in `intake.toml`. Document any removed upstream safeguard under `[[disabled_protections]]`
- Use `sdk/platform` input helpers in the client: `CheckRegularInput` (FIFO-safe regular file check), `CheckDistinctPaths` (`ErrSamePath` alias rejection), and `FileArg` (leading-dash protection)
- The wire contract is the manifest sidecar, the catalog in `locales/`, the variables such as `NCLY_JSON` and `NCLY_NO_INPUT`, and the answer envelope
- The exit codes of the wire contract are 0, 1, 2, 75, 78, 130, and 143. `docs/reference/contract/providers.md` links each rule
- Core gives each granted key as `<SERVICE>_API_KEY`. When keys live in a fnox store, run live tests under `fnox exec --only <NAMES> --if-missing error -- <command>`
- A password of a file of the user, such as a PDF, is no key of a service. It passes through a flag that names a file, such as `--password-file`
- Each retry or poll stops after at most 10 attempts and 60 seconds of backoff. Each test stops after at most 120 seconds
- When `just limits` or another hook refuses what you wrote, change what you wrote. Never change a check, its limits, or a decision record
- The manifest of a provider stays one file, because the host reads it whole. `just limits` skips it, as it skips the intake, the progress record and the live plan
- Reserve Copier and `nicely-provider-template` for standalone repositories
- Start with an empty environment. Set absolute scratch paths for HOME, TMPDIR and all XDG directories, including XDG_BIN_HOME and XDG_DATA_HOME
- Put the owned bin directory first on PATH. Include only verified tools and keep builds offline
- Verify that both XDG_BIN_HOME and XDG_DATA_HOME resolve inside the [owned environment](../../../docs/reference/contract/distillation-attempts.md#owned-workspace-and-build). Stop otherwise
- Only there, run `just install ncly <tool>` for temporary verification. Permanent installation requires a separate grant after `ready`
- Check the resolved executable, provider, manifest, catalogs and skill against their recorded paths and fingerprints before use

## Records

A provider has no `spec.md`. So the `id` of an `unknown` fact of the intake holds the `id` of the row that it blocks. This holds until the contract settles build records for providers.

## The error map

- Each code has one exit, as `docs/reference/contract/error-codes.md` defines
- Use a core code when its meaning fits, such as `AUTH_REJECTED`, `PREREQ_MISSING`, or `USAGE_INVALID`. An invalid input of a wrapped program can also take an own code with exit 2. Declare each own code in `[[errors]]`. Give different codes to refusals that need different fixes, such as an invalid input and an occupied output, unless the contract gives both one code
- Keep the stderr patterns in one table. Cite the saved source for each pattern. Test an unmatched failure as `RUNTIME` with exit 1
- A hint names what the user changes. When the intake gives the valid range or format of an input, check it before the call, and name it in the hint. Declare numeric `minimum`/`maximum` bounds, closed `values`, and `flag_groups` in `manifest.toml` so core enforces them before execution
- A temporary failure of the tool gives `TEMPORARY` with exit 75 only when `docs/reference/contract/retry-safety.md` holds
- Return a typed error for each code: a Go error type, or an Effect tagged error

## Tests

Unset `NCLY_TEST_TARGET` and `NCLY_DISTILL_LIVE` before offline tests.
Run `go test -v -count=1 ./providers/<tool>/...` with the required programs on `PATH`.
Repeat with each required program absent from `PATH`. Keep the Go tools available.
Use fake dependencies for offline calls. Run `provider.Check(Provider)` in an offline Go test.
Before writing handlers, list each own code, expected exit and test name in the private checklist.
For each own code, record a passing test name and the exact code and exit it asserts in both environments.
Reject a skipped case even if its parent test passes.

For a Go handler that must refuse identically in both modes, use [Direct handler tests](../../../docs/reference/contract/direct-handler-tests.md).
Use `providertest.Cancels` for portable Linux and macOS `SIGINT`/`SIGTERM` cancellation checks instead of hand-rolling polling loops or FIFOs.
Use validated arguments and flags without `dry-run`. Supply the provider's printer and isolated fixtures.
For a usage error, protect the entire fixture directory with one call.

```go
sub, _ := fs.Sub(locales, "locales")
bundle, _ := i18n.Load(i18n.Locales(), sub)
printer := bundle.Printer("en")
call := provider.Call{
    Path: tc.path, Args: tc.args, Flags: tc.flags, Lists: tc.lists, Printer: printer,
}
want := contract.Verdict{Lead: tc.wantCode, Exit: contract.ExitUsage}
providertest.Refuses(t, Provider, call, want, dir)
```

The helper checks the verdict and protected paths in JSON mode. Use the `refuses` scenario for actual process exits and coverage.
Test each mode separately when the expected results differ.

- Give the command an empty `PATH` and otherwise valid inputs. Expect `PREREQ_MISSING` with exit 78 in both modes for a required program
- For each supported format, test a valid input and malformed data. Include truncated data and inconsistent lengths where applicable
- Test a symlink followed by `..`, a missing parent followed by `..`, and a filename starting with `-` in both modes
- Simulate a tool that exits zero with truncated output. Assert failure, no publication and no change to protected files
- Check [publication](effects.md#a-new-local-file) with an occupied path, a competing writer and `umask 077`. Verify cleanup after failures
- Check the result content against a known fixture. For a lossless conversion, decode it and compare the promised values exactly
- Check localized stdout separately from JSON. Follow the [dry-run rules](../../../docs/reference/contract/operations.md) for checks that only execution can make

Before a fix, trace the failure through the client, command and test. Check that the assertion fails for the defect.

## The checklist

Keep the checklist, test map and notes in the private workspace. Never add them to the provider or the commit.
Under the title of a step, give each check of its "Done when" its own line. Write the command and its result, or the file that you read and what it shows. Then tick the step:

```markdown
- [x] 4. The client and the error map
  - `go test ./providers/jq/client -run TestRead -count=1`: exit 0, 2 names
  - `rg -n 'StatusCode|[Ee]xit[Cc]ode|[Ss]tderr' providers/jq --glob '!**/client/**'`: exit 1, no hit
  - Read `providers/jq/client/errors.go`: each row cites an intake fact, and the last branch gives `RUNTIME`
```

A name of checks, such as "the `rg` checks of review.md" or "the wave query", is no command. A script that runs several checks counts as one command, when it stays in the scratch folder.

## The skill of the provider

The skill teaches when to use each command, not how, because `ncly describe` gives the flags. Its description names in plain words the jobs that a user asks for, such as "convert a video". Then an agent finds the provider from the job alone. Point readers to `ncly describe <tool> <command> --json` for flags and result schemas, never to a group path. Declared provider error codes live in `manifest.toml`.
