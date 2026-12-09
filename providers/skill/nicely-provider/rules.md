# Rules of the code

This file holds the rules of the code, the records, the error map, the tests, and the skill of a provider, for the `nicely-provider` skill. Read it before step 2.

## Code

- Write the provider in Go with `sdk/`, or in TypeScript with Effect v4. A TypeScript provider speaks the same wire contract as a Go one. The first one, the `media-library-cleaner` pilot, brings its SDK and its install path, because `scripts/install.sh` builds only Go
- The wire contract is the manifest sidecar, the catalog in `locales/`, the variables such as `NCLY_JSON` and `NCLY_NO_INPUT`, and the answer envelope
- The exit codes of the wire contract are 0, 1, 2, 75, 78, 130, and 143. `docs/north-star/contract/providers.md` links each rule
- Core gives each granted key as `<SERVICE>_API_KEY`. When keys live in a fnox store, run live tests under `fnox exec --only <NAMES> --if-missing error -- <command>`
- A password of a file of the user, such as a PDF, is no key of a service. It passes through a flag that names a file, such as `--password-file`
- Each retry or poll stops after at most 10 attempts and 60 seconds of backoff. Each test stops after at most 120 seconds
- When `just limits` or another hook refuses what you wrote, change what you wrote. Never change a check, its limits, or a decision record
- The manifest of a provider stays one file, because the host reads it whole. `just limits` skips it, as it skips the intake and the progress record
- These steps replace the Copier template and its `nicely-provider-template` skill for a tool
- `just install` builds each folder of `providers/` that has a main in `cmd/ncly-<slug>/`

## Records

A provider has no `spec.md`. So the `id` of an `unknown` fact of the intake holds the `id` of the row that it blocks. This holds until the contract settles build records for providers.

## The error map

- Each code has one exit, as `docs/north-star/contract/error-codes.md` defines
- Use a core code when its meaning fits, such as `AUTH_REJECTED`, `PREREQ_MISSING`, or `USAGE_INVALID`. Declare each own code in `[[errors]]`
- Keep the stderr patterns in one table. Every other exit becomes `RUNTIME` with exit 1
- A hint names what the user changes. When the intake gives the valid range or format of an input, check it before the call, and name it in the hint
- A temporary failure of the tool gives `TEMPORARY` with exit 75 only when `docs/north-star/contract/retry-safety.md` holds
- Return a typed error for each code: a Go error type, or an Effect tagged error

## Tests

- Each assertion can fail: no list of accepted codes, no check that is always true, no early return
- Before a fix, find where the failure comes from: the client first, then the command, then the test

## The skill of the provider

The skill teaches when to use each command, not how, because `ncly describe` gives the flags. Its description names in plain words the jobs that a user asks for, such as "convert a video". Then an agent finds the provider from the job alone.
