# Provider review

Use this checklist when reviewing an official provider candidate. The user or harness chooses the reviewer and review cadence.
Review the full request first, then corrections, open findings, and affected checks.
Verify the tested revision, frozen selection, grants, owned environment, and build fingerprints before executing anything.
Keep all effects inside the authorized scope. Never publish or install permanently during review.
In a first review, execute every check that applies, in your session, on the revision under review. A check that does not apply is not required.
End the report with `Unfinished required checks:`. Under it, name each required check that you did not finish by its bold title and reason, or write `None`.
Never state that the review is incomplete outside that list.
In a follow-up, read the report of the previous round. Execute the checks that the change affects, and each check that its list names. Without that list, execute every check that applies.
Approve only when your list is `None`. A part that its check lets you skip or record as unverified does not block.
Judge open findings and the effects of the correction, including regressions.
A blocker prevents safe or correct use. A should is a required correction that does not. Classify by effect, not by round.
In a follow-up, open a new blocker whenever you find one, even an old one.
Open a new should only for a defect that the correction introduced, or that a check of the previous list finds.
When the previous report has no such list, any check may open a new should.
Report any other old defect outside the findings, as a note that does not block. An unexplained hit stays a finding.

Run checks from the candidate root with `P=providers/<tool>`. Check `rg --version` and `jq --version`.
`<client>` is the glob for client files, such as `providers/<tool>/client/**`.
Read every hit.

Report one row for each check with a hit or a finding, in this form:

```text
| Check | Command | Count | Hits without a reason | Accepted hits, each with a reason |
```

Give each hit's file and line. Name the other checks that ran in one more row, by bold title. Reject unexplained hits and open blockers or should findings.

## 0. Coverage

Follow every check in [coverage](review/jobs.md).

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
- **The jobs reach the use-nicely skill.** Follow the theme link from `skills/use-nicely/SKILL.md`. Confirm that one row names the provider and covers the selected jobs. For an existing theme, check that the registration leaves `SKILL.md` unchanged

## 5. Prerequisites

Follow every check in [prerequisites](review/prerequisites.md).

## 6. Effects and gaps

See [effects](effects.md) and [gaps](gaps.md).

- **Intake constraints bind fixes.** Read every inference and experiment in `$P/intake.toml` before suggesting an upstream flag or rejecting a warning. For each malformed input that the intake says a selected job must refuse, run the real call. Run its dry run first when the command supports one. Expect the same declared error code and its exit from each. For a structured file input, also cut a valid input inside each declared section, and make each declared size disagree with the content. Skip a gap of a `blocked` or `out-of-scope` row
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

Follow every check in [live tests](review/live.md).
