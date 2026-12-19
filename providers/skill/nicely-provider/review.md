# Provider review

Use a fresh independent reviewer for each round. Follow [review events](../../../docs/north-star/contract/distillation-verdict.md#review-events).
Review the full request first, then corrections, open findings and affected checks.
Verify the tested revision, approved selection, grants, owned environment and build fingerprints before executing anything.
Keep all effects inside the authorized scope. Never publish or install permanently during review.
In a first review, execute every check that applies, in your session, on the revision under review.
In a follow-up, read the report of the previous round. Execute the checks that the change affects, and each check that this report marks as required but not executed. Without that report, or when it does not say which checks were required, execute every check that applies.
Report each check that you did not execute, with the reason, and say whether this round required it.
Approve only when every check that this round requires ran. A part that its check lets you skip or record as unverified does not block.
Judge open findings and the effects of the correction, including regressions.
A blocker prevents safe or correct use. A should is a required correction that does not. Classify by effect, not by round.
In a follow-up, open a new blocker whenever you find one, even an old one.
Open a new should only for a defect that the correction introduced, or that a check finds on its first run.

Run checks from the candidate root with `P=providers/<tool>`. Check `rg --version` and `jq --version`.
`<client>` is the glob for client files, such as `providers/<tool>/client/**`.
Read every hit.

Report one row per check, in this form:

```text
| Check | Command | Count | Hits without a reason | Accepted hits, each with a reason |
```

Give each hit's file and line. Reject unexplained hits and open blockers or should findings.

## 0. Coverage

For versioned records, run `just distill check <tool>` and `just distill status <tool> --workspace <dir>`.
The status command only reads the workspace.
Expect the candidate inventory, selection and saved sources to match the workspace byte for byte. The independent match already compared their meaning.
Check every selected ID against current receipts, including earlier waves and internal jobs.
Use the manual [coverage queries](review/jobs.md) only for legacy records.

## 1. Identity and home

- **The name is the tool.** Run `awk '/^\[/{exit} /^(domain|name)[ \t]*=/' $P/manifest.toml`, which reads only the keys before the first table. Expect `domain = "<tool>"` and no `name`
- **Own codes carry the prefix.** Run `rg -n '^code\s*=' $P/manifest.toml`. Expect each code to start with the uppercase name of the tool and `_`
- **The provider stays in its folder.** Run `git diff --stat origin/main...HEAD -- . ":!$P"`. Expect only registration files, such as `scripts/install.sh`, each with a reason

## 2 and 3. One client and errors

Follow every check in [client and errors](review/client-errors.md).

## 4. Manifest and commands

- **Human output and dry-run readiness.** Select a command that needs a program and supports `--dry-run`. Without one, record that and skip this check. Unset `NCLY_JSON`. Run `ncly <tool> <command> --dry-run` with valid inputs. Expect non-empty text on stdout and no JSON envelope. With an empty `PATH`, run the same dry run through the absolute path of `ncly`. Expect `PREREQ_MISSING` and exit 78. When a real call is authorized, run the same call without `--dry-run` on its test target, with inputs whose result is not empty. Expect non-empty text on stdout. Without that authorization, or without such inputs, record that part as unverified
- **Describe answers.** Run `ncly describe <tool> --json`. Expect exit 0
- **Each command declares itself.** Read each executable `[[commands]]` of `$P/manifest.toml`. Expect its `effects`, its result schema unless the result is `text`, and `requires.keys` for each key that the client reads
- **A dry run changes nothing.** For each command that writes or bills, run it with `--dry-run --json` on the test target. Expect `pending_checks` in the answer, and the same test target before and after
- **Each command is a bounded operation.** Read each handler. Expect no relay of arbitrary arguments to the tool
- **Text lives in the catalog.** Run `rg -n 'fmt\.Errorf\("[A-Z]|errors\.New\("[A-Z]|[Mm]essage:|[Hh]int:' $P`. Expect each message and hint in `$P/locales/en.toml`
- **The skill teaches when.** Run `ncly skill view <tool>`. Expect exit 0, only the commands of the manifest, and no list of the flags that describe gives
- **The jobs reach the use-nicely skill.** Read the description of `skills/use-nicely/SKILL.md`. Manually confirm the public tool name and selected jobs

## 5. Prerequisites

Follow every check in [prerequisites](review/prerequisites.md).

## 6. Effects and gaps

See [effects](effects.md) and [gaps](gaps.md).

- **Intake constraints bind fixes.** Read every inference and experiment in `$P/intake.toml` before suggesting an upstream flag or rejecting a warning. For each malformed input that the intake says a selected job must refuse, run the real call. Run its dry run first when the command supports one. Expect the same declared error code and its exit from each. Skip a gap of a `blocked` or `out-of-scope` row
- **A create never runs twice.** Read each command that creates an entity in a tool with the `create-repeats` gap. Expect `modes.recorded`. Expect a key or a name derived from the run ID, or a step that is `non_repeatable` or `paid`
- **A bill or partial work is recorded.** Read each command that bills or can leave reusable partial work. Expect `modes.recorded`, and a `paid` step for each request that may bill
- **A delete or an overwrite needs a confirmation.** Run `rg -n -i 'delete|remove|overwrite|replace|purge' $P/manifest.toml`. Expect a `force` flag on each such command. Expect a test in non-interactive mode without it that asserts `CONFIRMATION_REQUIRED` and exit 2
- **Each recorded command survives a kill.** Run `rg -n 'recorded *= *true' $P/manifest.toml`, then `rg -l -i 'boundary' $P/testdata`. Expect a boundary scenario for each recorded command
- **A later job is two commands.** For a job that the tool finishes later, expect a recorded `submit` whose record keeps the job ID. Expect a `status` that only reads
- **Each gap is absorbed, never hidden.** For each gap of the tool that `$P/intake.toml` names, read the client and the tests. Expect its compensation and its test, or a `blocked` row with that `gap`. A prompt that no flag turns off gives an `out-of-scope` row with `interactive` instead. Expect a backlog item, and no workaround, for a gap that needs a capability that Nicely lacks

- **Created files respect the umask.** For each command that creates a file, set `umask 077` and run `<command>` with valid inputs. When it accepts a source, give that source mode `0644`. Inspect every output file that remains after the run, however the command published it. Expect no permission bit for the group or for others. Read how the command writes each file. Expect each file to lack those bits before any path outside a folder of mode `0700` names it. When a wrapped program creates the file, expect a folder of mode `0700`, or evidence of the mode it gives. A file that replaces another may keep the mode of the file that it replaces. When no command creates a file, record that and skip this check
- **Promises have evidence.** Read each refusal or check that the spec, the skill and the command help of the provider promise. Expect a test for every condition that a promise states. For each promise without one, request narrower wording or tests, and name every missing condition at once

## 7. Keys

- **No key in the repository.** Run `just gitleaks`, then `rg -n -i "(api[_-]?key|token|password|secret)\s*[:=]\s*[\"']\w" $P`. Expect both clean
- **No key in a flag.** Run `rg -n -i 'name\s*=\s*"[a-z-]*(key|token|password|secret)"' $P/manifest.toml`. Expect no hit

## 8. Live tests

- **Offline tests actually execute.** Unset `NCLY_TEST_TARGET` and `NCLY_DISTILL_LIVE`. Run `go test -v -count=1 ./$P/...`. Expect the provider check to run. For each own error code, find one test that ran without a skip, and read it. Expect it to assert that code and its exit
- **Each tested row has its own evidence.** For each `tested` row, verify its assertion ID, receipt and cleanup on this build. Expect each assertion of `$P/live.json` to show its job. Require a passing result per job and a second page for paging. Reject skips
- **Each failure path asserts a code.** Read each failure test. Expect one code and one exit, never a list of accepted codes
- **Each assertion can fail.** Run `rg -n 'toBeDefined\(\)|toBeTruthy\(\)|expect\.anything|\|\| true|^\s+return;?$'` on the tests. Expect each hit to check a real value, and no return before the assertions
- **Each wait is bounded.** Run `rg -n -i 'retry|backoff|poll|Schedule\.|for \{|while \(true\)|setInterval' $P`. Expect each wait and each test within the limits of `providers/skill/nicely-provider/rules.md`
- **The checks stay offline.** Unset both `NCLY_TEST_TARGET` and `NCLY_DISTILL_LIVE`. Run `just check`. Expect it to pass without a live test
- **The live tests pass.** Check each test and its effects first. Block prefix sweeps. Use an empty owned local target. Map frozen jobs to exact authorized test names. Run `NCLY_TEST_TARGET=<target> NCLY_DISTILL_LIVE=1 go test ./providers/<tool>/... -run '^(<approved-ids>)$' -count=1 -v`, under `fnox exec` when the keys live in fnox. Count passes, failures and skips. Reject missing tests. Raw tests earn no credit
- **The test target is clean.** After the run, list the test target. Expect an empty target and unchanged siblings
- **Each blocked row is real.** Expect the `last_failure` of each `blocked` row to name the missing access or sandbox, or the exact error after the fix rounds of step 6
