---
name: nicely-provider
description: Use to distill a CLI or an HTTP API into an ncly provider, to extend a provider, or to review one.
---

# Nicely providers

Distillation turns a tool into a provider that `ncly` runs. The live tool is the only authority. A command is done when its live test passes against the real tool.

## Words

- A **tool** is the external CLI or HTTP API that you distill. It is never the provider
- A **provider** gives the tool to `ncly`. The contract still calls it an extension
- A **tool operation** is one operation of the tool: a subcommand of the CLI, or a method and path of the OpenAPI document. In the index, it reads as `remote add` for a CLI, or as `GET /items` for an HTTP API
- The **operation index**, `providers/<tool>/INDEX.md`, has one row per tool operation. A row is `missing`, `implemented`, `tested`, `blocked` with the exact error, or `out-of-scope` with a reason of step 3
- A **resource** is a kind of entity of the tool, named in the command path, such as `item` in `jellyfin item list`

## Scope

Version 1 distills CLIs and HTTP APIs. For an HTTP API without an OpenAPI document, write one from its docs for every documented operation. The index then has a row for each. MCP servers come in version 2, and computer use later. For another kind of tool, stop and tell the human.

## Rules of every step

- Work in a worktree of the Nicely repository. Each path below starts at its root. The provider lives in `providers/<tool>/`, one folder per tool
- These steps replace the Copier template and its `nicely-extension` skill for a tool
- Name the provider after its tool, in one lowercase word, such as `jellyfin` or `mlc`. Its manifest sets `domain = "<tool>"` and no `name`, and its own codes start with `<TOOL>_`
- This name wins over "Neither part names the wrapped tool" in `docs/north-star/contract/extension-identity.md` until the contract follows it
- Write the provider in Go with `sdk/`, or in TypeScript with Effect v4. A TypeScript provider speaks the same wire contract as a Go one
- The wire contract is the manifest sidecar, the catalog in `locales/`, the variables such as `NCLY_JSON` and `NCLY_NO_INPUT`, and the answer envelope
- The exit codes of the wire contract are 0, 1, 2, 75, 78, 130, and 143. `docs/north-star/contract/extensions.md` links each rule
- A key never enters the repository, a flag, or a log. Declare it in `requires.keys`. The human stores and grants it, as `ncly skill view nicely-auth` says
- Core gives each granted key as `<SERVICE>_API_KEY`. When keys live in a fnox store, run live tests under `fnox exec --only <NAMES> --if-missing error -- <command>`
- Each retry or poll stops after at most 10 attempts and 60 seconds of backoff. Each test stops after at most 120 seconds

## Steps

Do the steps in order. Give the index counts per status in each progress report.

1. **Access and a test target.** In one message, ask the human for a test target, and to store each key with its smallest scope. A test target is a sandbox server, a test library, or a scratch folder that live tests may change. It is never production. A grant binds to the path of the installed executable. So the human grants each key at the end of step 5, when the provider is installed at its test path. Until access comes, do steps 2 to 5, then mark each in-scope row `blocked` with what is missing.
   Done when the test target exists and each key is stored, or the human knows what is missing.
2. **The machine contract and one client.** For a CLI, read its `--help` tree, its manual page, its `--json` output, and its exit codes. For an HTTP API, read its OpenAPI document. Record each fact in `providers/<tool>/intake.toml`, as "The intake record" of `docs/north-star/contract/build-records.md` says. A provider has no `spec.md`. So the `id` of an `unknown` fact holds the exact `Tool operation` cell of the row that it blocks. This holds until the contract settles build records for providers. Run only experiments that neither write nor bill, on the test target. Then make one typed client: generate it from the OpenAPI document, or write the one module that runs the CLI. Handlers call the client, never the tool.
   Done when no handler sends a request or starts a process. A read through the client answers from the test target, unless access is missing.
3. **The operation index.** Write the index as a Markdown table: `| Tool operation | Class | Command | Status | Evidence |`. Give each tool operation a row and one class. A `command` row names the command that exposes it, alone or composed with others. An `internal` row names its use, such as paging. An `out-of-scope` row gives one of five reasons: `deprecated`, `duplicate`, `interactive`, `tool-upkeep`, or `excluded-by-human`. `tool-upkeep` is the upkeep of the tool itself, such as its update, and `excluded-by-human` quotes the human. The human narrows the scope, never you, and cost is no reason. The first line is `Skill: <sha>`, from `git log -1 --format=%H -- extensions/skill/nicely-provider`.
   Done when the index has one row for each tool operation of the source, and each row has a class.
4. **The error map.** In the client only, map each exit code, stderr pattern, and HTTP status of the tool to one Nicely code. Each code has one exit, as `docs/north-star/contract/error-codes.md` defines. Use a core code when its meaning fits, such as `AUTH_REJECTED`, `PREREQ_MISSING`, or `USAGE_INVALID`. Declare each own code in `[[errors]]`. Keep the stderr patterns in one table. Every other exit becomes `RUNTIME` with exit 1. A temporary failure of the tool gives `TEMPORARY` with exit 75 only when `docs/north-star/contract/retry-safety.md` holds. Return a typed error for each code: a Go error type, or an Effect tagged error.
   Done when each row of the map cites its intake fact or its live test. No file outside the client reads a status or stderr.
5. **The manifest and the commands.** Build in waves of one resource from the index. Give each in-scope row a command, alone or composed with other rows. Declare its effects, its result schema unless the result is `text`, `requires.keys`, and `requires.bins` with the version and the install commands of each program. A command that writes or bills gets `modes.dry_run`, whose answer gives `pending_checks`. A write observes the state through the client, creates what is missing, and changes only what differs. A command that bills or can leave reusable partial work also sets `modes.recorded`, and records a run before its first such effect, as `docs/north-star/contract/operations.md` says. Each message and hint lives in `locales/en.toml`. The skill of the provider teaches when to use each command, not how, because `ncly describe` gives the flags. Its description names in plain words the jobs that a user asks for, such as "convert a video". Then an agent finds the provider from the job alone. `just install` builds only `extensions/` now, so the first provider extends `scripts/install.sh` to `providers/`. Mark each row whose command runs `implemented`, then ask the human to grant each key to the installed provider.
   Done when `ncly describe <tool> --json` exits 0 and lists the command of each `command` row.
6. **Live tests.** Before you grade a row, confirm through `ncly` that each granted key reaches the test target. For each in-scope row, run the real `ncly` command against the test target. Cover each failure path, which asserts its code and its exit. Cover create, update, and a repeat that changes nothing only for the operations that the tool has, so a read-only tool has none. Run a recorded command twice with the same `--run-id`, and verify that no second paid step starts. Each assertion can fail: no list of accepted codes, no check that is always true, no early return. Live tests run only when the environment names the test target, so `just check` stays offline. Before a fix, find where the failure comes from: the client first, then the command, then the test. After three fix rounds on one row that the tool blocks, mark the row `blocked` with the exact error. Give each test entity a fixed prefix, and delete such entities at the start and at the end.
   Done when each in-scope row is `blocked`, or `tested` by a passing assertion on its own operation. For paging, that is a result of the second page. After a full run, a list of the test target shows no entity with the prefix.
7. **Independent review.** A new agent that wrote none of the provider runs each check of `extensions/skill/nicely-provider/review.md`. For each check, it reports the command, the count, and the file and line of each hit. "Looks fine" is not an answer. Fix each hit, then ask a new agent for the next review.
   Done when a review reports no hit without a reason.
8. **Definition of done.** Each tool operation has a class, and each in-scope row is `tested`, or `blocked` with its exact error. No code outside the client calls the tool. The last review is clean, and the test target holds no test entity. Report the counts per status, and each `blocked` row with its error. A claim of done while one in-scope row is `missing` is false.

## Extend or review a provider

To review a provider, run each check of `extensions/skill/nicely-provider/review.md`, and report as it says.

To extend a provider, or to bring it to this bar, run those checks first. Rebuild the index from their results and from the current version of the tool. A row keeps its status only when the review passes it. Then continue from the first step that is not done.
