# Provider review

A new agent that wrote none of the provider runs this review, at step 7 of the `nicely-provider` skill. `ncly skill view nicely-provider` prints that skill. `ncly` serves no copy of this file, so read it in the Nicely checkout that holds the provider.

The checks need `rg` and `jq`: `rg --version` and `jq --version` confirm them. A package manager installs both, such as `brew install ripgrep jq`. Run every check from the root of the checkout, after `P=providers/<tool>`. A search finds candidates, so read each hit. `<client>` is the glob of the client's files from the root of the checkout, such as `providers/<tool>/client/**`.

Report one row per check, in this form:

```text
| Check | Command | Count | Hits without a reason | Accepted hits, each with a reason |
```

Give the file and the line of each hit. "Looks fine" is not an answer. The verdict is clean only when no hit lacks a reason.

## 0. Coverage

Run this section first. The other sections judge only the code that exists.

- **Each tool operation has one row.** List the unique operations of the source that `$P/intake.toml` names, sorted, in `source.txt`. For an OpenAPI document, run `jq -r '.paths | to_entries[] | .key as $p | .value | keys[] | select(test("^(get|put|post|delete|options|head|patch|trace)$")) | "\(ascii_upcase) \($p)"' <openapi.json> | sort -u > source.txt`. For a CLI, walk its `--help` tree and write each command path, such as `remote add`, one per line. Then run `rg '^\|' $P/INDEX.md | tail -n +3 | cut -d '|' -f 2 | sed 's/^ *//; s/ *$//' | sort > index.txt`. Report each omission that `comm -23 source.txt index.txt` lists, each duplicate that `uniq -d index.txt` lists, and each stale row that `comm -13 source.txt index.txt` lists. Expect none. An `out-of-scope` operation keeps its row, with its reason
- **No row is left to build.** Run `rg -c '\| *(missing|implemented) *\|' $P/INDEX.md`. Expect no output
- **Each closed row has its evidence.** Run `rg -n '\| *(blocked|out-of-scope) *\|' $P/INDEX.md`. Expect the exact error on each `blocked` row. Expect a reason of step 3 of the skill on each `out-of-scope` row
- **The index matches the commands.** Run `ncly describe <tool> --json`. Expect each `command` row to name a path of the answer. Expect each executable command path that exposes a tool operation to be in a row. List the other paths apart, each with its reason, such as the provider root, a group, or a support command of the provider alone
- **The index follows the current skill.** Compare the `Skill:` line of `$P/INDEX.md` with `git log -1 --format=%H -- extensions/skill/nicely-provider`. Expect the same SHA. For a newer skill, the author reads it again and adds the rows that it asks for

## 1. Identity and home

- **The name is the tool.** Run `awk '/^\[/{exit} /^(domain|name)[ \t]*=/' $P/manifest.toml`, which reads only the keys before the first table. Expect `domain = "<tool>"` and no `name`
- **Own codes carry the prefix.** Run `rg -n '^code\s*=' $P/manifest.toml`. Expect each code to start with the uppercase name of the tool and `_`
- **The provider stays in its folder.** Run `git diff --stat origin/main...HEAD -- . ":!$P"`. Expect only registration files, such as `scripts/install.sh`, each with a reason

## 2. One client

- **No call outside the client.** Run `rg -n 'net/http|exec\.Command|sdk/(wrap|runner)|fetch\(|HttpClient|ChildProcess|child_process|Command\.make' $P --glob '!<client>'`. Expect no hit
- **The client is complete.** Read the client. Expect a client generated from the OpenAPI document of `$P/intake.toml`, or one function per `command` and `internal` row
- **Answers are typed.** Read the decoding of each answer. Expect a typed value, and `RUNTIME` for a missing or malformed field. Run `rg -n 'as unknown as|as any|: any\b' $P`. Expect no hit

## 3. Errors

- **The map lives in the client.** Run `rg -n 'StatusCode|\.status\b|[Ee]xit[Cc]ode|[Ss]tderr' $P --glob '!<client>'`. Expect no hit outside the tests
- **No match on free text at a call site.** Run `rg -n 'strings\.(Contains|HasPrefix|HasSuffix|EqualFold)\(|regexp\.|\.includes\(|\.match\(|RegExp|startsWith\(' $P`. Expect error matches only in the one table of stderr patterns in the client
- **No exit passes through.** Read the exit mapping of the client. Expect a last branch that answers `RUNTIME` with exit 1
- **Each map row has evidence.** Read the error map. Expect each row to cite an intake fact or a live test
- **Each own code is declared and tested.** Run `rg -o '<TOOL>_[A-Z0-9_]+' $P | sort -u`, with the uppercase name of the tool. Expect the same set in the code, in `[[errors]]` or `[[warnings]]` of the manifest, and in the tests
- **Exit 75 keeps retry safety.** Run `rg -n -i '\b75\b|temporary' $P`. Expect each hit to prove that no paid request started, and that each effect is safe to repeat

## 4. Manifest and commands

- **Describe answers.** Run `ncly describe <tool> --json`. Expect exit 0
- **Each command declares itself.** Read each executable `[[commands]]` of `$P/manifest.toml`. Expect its `effects`, its result schema unless the result is `text`, and `requires.keys` for each key that the client reads
- **Programs can be installed.** Expect a `[programs.<name>]` table with `version` and `install` for each name of `requires.bins`. Run `ncly doctor <tool> --json`, and expect a check for each program that is not `conditional`
- **A dry run changes nothing.** For each command that writes or bills, run it with `--dry-run --json` on the test target. Expect `pending_checks` in the answer, and the same test target before and after
- **Each command is a bounded operation.** Read each handler. Expect no relay of arbitrary arguments to the tool
- **Text lives in the catalog.** Run `rg -n 'fmt\.Errorf\("[A-Z]|errors\.New\("[A-Z]|[Mm]essage:|[Hh]int:' $P`. Expect each message and hint in `$P/locales/en.toml`
- **The skill teaches when.** Run `ncly skill view <tool>`. Expect exit 0, only the commands of the manifest, and no list of the flags that describe gives

## 5. Keys

- **No key in the repository.** Run `just gitleaks`, then `rg -n -i "(api[_-]?key|token|password|secret)\s*[:=]\s*[\"']\w" $P`. Expect both clean
- **No key in a flag.** Run `rg -n -i 'name\s*=\s*"[a-z-]*(key|token|password|secret)"' $P/manifest.toml`. Expect no hit

## 6. Live tests

- **Each tested row has its own evidence.** For each `tested` row, cite the file and line of a passing assertion that exercised that tool operation on the test target. A test of a shared command proves only the operation that it exercised, so paging needs a result from the second page. A skipped test is no evidence. Expect a citation for each row
- **Each failure path asserts a code.** Read each failure test. Expect one code and one exit, never a list of accepted codes
- **Each assertion can fail.** Run `rg -n 'toBeDefined\(\)|toBeTruthy\(\)|expect\.anything|\|\| true|^\s+return;?$'` on the tests. Expect each hit to check a real value, and no return before the assertions
- **Each wait is bounded.** Run `rg -n -i 'retry|backoff|poll|Schedule\.|for \{|while \(true\)|setInterval' $P`. Expect each wait and each test within the limits of the rules of the skill
- **The checks stay offline.** Run `just check` with no test target in the environment. Expect it to pass without a live test
- **The live tests pass.** Run the live tests yourself, under `fnox exec` when the keys live in fnox. Report the counts of passed, failed, and skipped tests
- **The test target is clean.** After the run, list the test target. Expect no entity with the test prefix
- **Each blocked row is real.** Expect each `blocked` row to name the missing access, or the exact error after the fix rounds of step 6
