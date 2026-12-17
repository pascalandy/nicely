# Provider review

Use a fresh independent reviewer for each round. Follow [review events](../../../docs/north-star/contract/distillation-verdict.md#review-events).
Review the full request first, then corrections, open findings and affected checks.
Verify the tested revision, approved selection, grants, owned environment and build fingerprints before executing anything.
Keep all effects inside the authorized scope. Never publish or install permanently during review.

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
Compare the inventory with saved sources and the selection with the human decision.
Check every selected ID against current receipts, including earlier waves and internal jobs.
Use the manual [coverage queries](review/jobs.md) only for legacy records.

## 1. Identity and home

- **The name is the tool.** Run `awk '/^\[/{exit} /^(domain|name)[ \t]*=/' $P/manifest.toml`, which reads only the keys before the first table. Expect `domain = "<tool>"` and no `name`
- **Own codes carry the prefix.** Run `rg -n '^code\s*=' $P/manifest.toml`. Expect each code to start with the uppercase name of the tool and `_`
- **The provider stays in its folder.** Run `git diff --stat origin/main...HEAD -- . ":!$P"`. Expect only registration files, such as `scripts/install.sh`, each with a reason

## 2. One client

- **No call outside the client.** Run `rg -n 'net/http|exec\.Command|sdk/(wrap|runner)|fetch\(|HttpClient|ChildProcess|child_process|Command\.make' $P --glob '!<client>'`. Expect no hit
- **The client is complete.** Read the client. Expect a client generated from the OpenAPI document of `$P/intake.toml`, or one function per `command` and `internal` row that is `implemented` or `tested`
- **Answers are typed.** Read the decoding of each answer. Expect a typed value, and `RUNTIME` for a missing or malformed field. Run `rg -n 'as unknown as|as any|: any\b' $P`. Expect no hit

## 3. Errors

- **The map lives in the client.** Run `rg -n 'StatusCode|\.status\b|[Ee]xit[Cc]ode|[Ss]tderr' $P --glob '!<client>'`. Expect no hit outside the tests
- **No match on free text at a call site.** Run `rg -n 'strings\.(Contains|HasPrefix|HasSuffix|EqualFold)\(|regexp\.|\.includes\(|\.match\(|RegExp|startsWith\(' $P`. Expect error matches only in the one table of stderr patterns in the client
- **No exit passes through.** Read the exit mapping of the client. Expect a last branch that answers `RUNTIME` with exit 1
- **Each map row has evidence.** Read the error map. Expect each row to cite an intake fact or a live test
- **Each cited fact holds.** For each intake fact that the client or the error map uses, open its source at its revision. Expect the statement there. An `inference` on the shape of an answer needs a live test first
- **Each own code is declared and tested.** Run `rg -o '<TOOL>_[A-Z0-9_]+' $P | sort -u`, with the uppercase name of the tool. Expect the same set in the code, in `[[errors]]` or `[[warnings]]` of the manifest, and in the tests
- **Exit 75 keeps retry safety.** Run `rg -n -i '\b75\b|temporary' $P`. Expect each hit to prove that no paid request started, and that each effect is safe to repeat

## 4. Manifest and commands

- **Describe answers.** Run `ncly describe <tool> --json`. Expect exit 0
- **Each command declares itself.** Read each executable `[[commands]]` of `$P/manifest.toml`. Expect its `effects`, its result schema unless the result is `text`, and `requires.keys` for each key that the client reads
- **A dry run changes nothing.** For each command that writes or bills, run it with `--dry-run --json` on the test target. Expect `pending_checks` in the answer, and the same test target before and after
- **Each command is a bounded operation.** Read each handler. Expect no relay of arbitrary arguments to the tool
- **Text lives in the catalog.** Run `rg -n 'fmt\.Errorf\("[A-Z]|errors\.New\("[A-Z]|[Mm]essage:|[Hh]int:' $P`. Expect each message and hint in `$P/locales/en.toml`
- **The skill teaches when.** Run `ncly skill view <tool>`. Expect exit 0, only the commands of the manifest, and no list of the flags that describe gives
- **The jobs reach the use-nicely skill.** Read the description of `skills/use-nicely/SKILL.md`. Manually confirm the public tool name and selected jobs

## 5. Prerequisites

See [prerequisites](prerequisites.md).

- **Programs can be installed.** Expect a `[programs.<name>]` table with `version` and `install` for each name of `requires.bins`. Run `ncly doctor <tool> --json`, and expect a check for each program that is not `conditional`
- **A clean PATH fails with a fix.** For a provider that declares a program that is not `conditional`, run `env -i HOME="$HOME" PATH="$(mktemp -d)" "$(command -v ncly)" doctor <tool> --json`. Expect exit 78. Expect a failed check with `PREREQ_MISSING` and a hint for each program that is not `conditional`. Then run, with the same prefix, one call of the wave that runs such a program. Expect `PREREQ_MISSING` with exit 78, never exit 1. Skip this part when no call of the wave runs one
- **The install matches the tool graph.** For a tool that `docs/tool-graph/graph.toml` lists, expect each install command of the graph in `[programs.<name>].install`, and the tool `distilled` with the name of the provider
- **Each install command shows who runs it.** Read each command of `install`. Expect `sudo` as the first word of each command that needs it, and a `brew` command for macOS
- **Python runs through uv.** Run `rg -n '^\[programs\.(python|pip)' $P/manifest.toml`, then `rg -n '\b(python3?|pip3?)\b' $P --glob '!*.md'`. Expect no hit outside a `uv` call
- **Each ephemeral runner is pinned.** Run `rg -n '\b(uvx|npx|bunx|pnpm dlx|uv tool run)\b' $P`. Expect an exact version in each hit, such as `ruff@0.14.6`. Expect an offline probe of that package in preparation and in the status command
- **A login has a probe.** For a tool that keeps its own login, read the status command. Expect a probe that only reads, the network only under `--live`, and no interactive login

## 6. Effects and gaps

See [effects](effects.md) and [gaps](gaps.md).

- **A create never runs twice.** Read each command that creates an entity in a tool with the `create-repeats` gap. Expect `modes.recorded`. Expect a key or a name derived from the run ID, or a step that is `non_repeatable` or `paid`
- **A bill or partial work is recorded.** Read each command that bills or can leave reusable partial work. Expect `modes.recorded`, and a `paid` step for each request that may bill
- **A delete or an overwrite needs a confirmation.** Run `rg -n -i 'delete|remove|overwrite|replace|purge' $P/manifest.toml`. Expect a `force` flag on each such command. Expect a test in non-interactive mode without it that asserts `CONFIRMATION_REQUIRED` and exit 2
- **Each recorded command survives a kill.** Run `rg -n 'recorded *= *true' $P/manifest.toml`, then `rg -l -i 'boundary' $P/testdata`. Expect a boundary scenario for each recorded command
- **A later job is two commands.** For a job that the tool finishes later, expect a recorded `submit` whose record keeps the job ID. Expect a `status` that only reads
- **Each gap is absorbed, never hidden.** For each gap of the tool that `$P/intake.toml` names, read the client and the tests. Expect its compensation and its test, or a `blocked` row with that `gap`. A prompt that no flag turns off gives an `out-of-scope` row with `interactive` instead. Expect a backlog item, and no workaround, for a gap that needs a capability that Nicely lacks

## 7. Keys

- **No key in the repository.** Run `just gitleaks`, then `rg -n -i "(api[_-]?key|token|password|secret)\s*[:=]\s*[\"']\w" $P`. Expect both clean
- **No key in a flag.** Run `rg -n -i 'name\s*=\s*"[a-z-]*(key|token|password|secret)"' $P/manifest.toml`. Expect no hit

## 8. Live tests

- **Each tested row has its own evidence.** For each `tested` row, verify its assertion ID, receipt and cleanup on this build. Expect each assertion of `$P/live.json` to show its job. Require a passing result per job and a second page for paging. Reject skips
- **Each failure path asserts a code.** Read each failure test. Expect one code and one exit, never a list of accepted codes
- **Each assertion can fail.** Run `rg -n 'toBeDefined\(\)|toBeTruthy\(\)|expect\.anything|\|\| true|^\s+return;?$'` on the tests. Expect each hit to check a real value, and no return before the assertions
- **Each wait is bounded.** Run `rg -n -i 'retry|backoff|poll|Schedule\.|for \{|while \(true\)|setInterval' $P`. Expect each wait and each test within the limits of `providers/skill/nicely-provider/rules.md`
- **The checks stay offline.** Unset both `NCLY_TEST_TARGET` and `NCLY_DISTILL_LIVE`. Run `just check`. Expect it to pass without a live test
- **The live tests pass.** Check each test and its effects first. Block prefix sweeps. Use an empty owned local target. Map frozen jobs to exact authorized test names. Run `NCLY_TEST_TARGET=<target> NCLY_DISTILL_LIVE=1 go test ./providers/<tool>/... -run '^(<approved-ids>)$' -count=1 -v`, under `fnox exec` when the keys live in fnox. Count passes, failures and skips. Reject missing tests. Raw tests earn no credit
- **The test target is clean.** After the run, list the test target. Expect an empty target and unchanged siblings
- **Each blocked row is real.** Expect the `last_failure` of each `blocked` row to name the missing access or sandbox, or the exact error after the fix rounds of step 6
