---
name: nicely-provider
description: Use to distill a CLI or an HTTP API into an ncly provider, to extend a provider, or to review one.
---

# Nicely providers

Distillation turns a tool into a provider that `ncly` runs. The live tool is the only authority. A job is done when its live test passes against the real tool. A provider is done when the wave that the human chose is verified.

## Words

- A **tool** is the external CLI or HTTP API that you distill. It is never the provider
- A **job** is one result that a caller asks of the tool: a subcommand, a method and path, a flag-selected job, or a GraphQL field
- A **flag-selected job** is the flags that one call passes together to get one result, such as `-vn` of `ffmpeg` for a file without video
- The **progress record**, `providers/<tool>/progress.toml`, has one row per job. `providers/skill/nicely-provider/progress.md` defines its keys, its statuses, and its waves
- A **wave** is the jobs that the human chose to build and verify together
- A **resource** is a kind of entity of the tool, named in the command path, such as `item` in `jellyfin item list`

## Scope

Version 1 distills CLIs and HTTP APIs, GraphQL included. For an HTTP API without an OpenAPI document, write one from its docs for every documented operation. MCP servers come in version 2, and computer use later. For another kind of tool, or for OAuth with a refresh token that rotates, stop and tell the human.

## Rules of every step

- Work in a worktree of the Nicely repository. Each path below starts at its root. The provider lives in `providers/<tool>/`, one folder per tool
- These steps replace the Copier template and its `nicely-provider-template` skill for a tool
- Name the provider after its tool, in one lowercase word, such as `jellyfin` or `mlc`. Its manifest sets `domain = "<tool>"` and no `name`, and its own codes start with `<TOOL>_`. This name wins over "Neither part names the wrapped tool" in `docs/north-star/contract/provider-identity.md` until the contract follows it
- Write the provider in Go with `sdk/`, or in TypeScript with Effect v4. A TypeScript provider speaks the same wire contract as a Go one. The first one, the `media-library-cleaner` pilot, brings its SDK and its install path, because `scripts/install.sh` builds only Go
- The wire contract is the manifest sidecar, the catalog in `locales/`, the variables such as `NCLY_JSON` and `NCLY_NO_INPUT`, and the answer envelope
- The exit codes of the wire contract are 0, 1, 2, 75, 78, 130, and 143. `docs/north-star/contract/providers.md` links each rule
- A key never enters the repository, a flag, or a log. Declare it in `requires.keys`. The human stores and grants it, as `ncly skill view nicely-auth` says
- Core gives each granted key as `<SERVICE>_API_KEY`. When keys live in a fnox store, run live tests under `fnox exec --only <NAMES> --if-missing error -- <command>`
- Each retry or poll stops after at most 10 attempts and 60 seconds of backoff. Each test stops after at most 120 seconds

## Steps

Do the steps in order. Give the counts of the progress record per status in each progress report.

1. **Access and a test target.** In one message, ask the human for a test target and for access. A test target is a sandbox server, a test library, or a scratch folder that live tests may change. It is never production, except for a service without a sandbox, once the human agrees. `providers/skill/nicely-provider/prerequisites.md` gives that case, and the branch of each kind of access: no access, one API key, the login of the tool itself, or OAuth. Until access comes, do steps 2 to 5, then mark each row of the wave `blocked` with what is missing.
   Done when the test target exists and access works, or the human knows what is missing.
2. **The machine contract and one client.** For a CLI, read its `--help` tree, its manual page, its `--json` output, and its exit codes. For an HTTP API, read its OpenAPI document or its GraphQL schema. Find each gap that `providers/skill/nicely-provider/gaps.md` lists. Record each fact in `providers/<tool>/intake.toml`, as "The intake record" of `docs/north-star/contract/build-records.md` says. A provider has no `spec.md`. So the `id` of an `unknown` fact holds the `id` of the row that it blocks. This holds until the contract settles build records for providers. Run only experiments that neither write nor bill, on the test target. Then make one typed client: generate it from the document or the schema, or write the one module that runs the CLI. Handlers call the client, never the tool.
   Done when no handler sends a request or starts a process. A read through the client answers from the test target, unless access is missing.
3. **The progress record.** Write the progress record, with a row for each job of the source. One row for `POST /graphql`, or for an executable that its flags drive, is never enough. Each row is `command`, `internal`, or `out-of-scope` with its reason. Then ask the human which jobs form the first wave, and record their words. The human narrows the scope and chooses each wave, never you, and cost is no reason.
   Done when the progress record has one row for each job of the source, and the first wave quotes the human.
4. **The error map.** In the client only, map each exit code, stderr pattern, and HTTP status of the tool to one Nicely code. Each code has one exit, as `docs/north-star/contract/error-codes.md` defines. Use a core code when its meaning fits, such as `AUTH_REJECTED`, `PREREQ_MISSING`, or `USAGE_INVALID`. Declare each own code in `[[errors]]`. Keep the stderr patterns in one table. Every other exit becomes `RUNTIME` with exit 1. A temporary failure of the tool gives `TEMPORARY` with exit 75 only when `docs/north-star/contract/retry-safety.md` holds. Return a typed error for each code: a Go error type, or an Effect tagged error.
   Done when each row of the map cites its intake fact or its live test. No file outside the client reads a status or stderr.
5. **The manifest and the commands.** Build the chosen wave, one resource at a time. Give each row of the wave a command, alone or composed with other rows. Declare its effects, its result schema unless the result is `text`, and `requires.keys`. Declare each program as `providers/skill/nicely-provider/prerequisites.md` says, so a machine without it answers `PREREQ_MISSING` and names its fix. A command that writes or bills gets `modes.dry_run`, whose answer gives `pending_checks`. A write observes the state through the client, creates what is missing, and changes only what differs. Before a command that creates, deletes, overwrites, bills, or starts a job that ends later, read `providers/skill/nicely-provider/effects.md`. Each message and hint lives in `locales/en.toml`. The skill of the provider teaches when to use each command, not how, because `ncly describe` gives the flags. Its description names in plain words the jobs that a user asks for, such as "convert a video". Then an agent finds the provider from the job alone. `just install` builds each folder of `providers/` that has a main in `cmd/ncly-<slug>/`. Mark each row whose command runs `implemented`, then ask the human to grant each key to the installed provider.
   Done when `ncly describe <tool> --json` exits 0 and lists the command of each `command` row of the wave.
6. **Live tests.** Before you grade a row, confirm through `ncly` that each granted key reaches the test target. For each row of the wave, run the real `ncly` command against the test target. Cover each failure path, which asserts its code and its exit. Cover create, update, and a repeat that changes nothing only for the operations that the tool has, so a read-only tool has none. Run a recorded command twice with the same `--run-id`, and verify that no second paid step starts. Each assertion can fail: no list of accepted codes, no check that is always true, no early return. Live tests run only when the environment names the test target, so `just check` stays offline. Before a fix, find where the failure comes from: the client first, then the command, then the test. After three fix rounds on one row that the tool blocks, mark the row `blocked` with the exact error. A gap without a compensation blocks its row too, never a success, as `providers/skill/nicely-provider/gaps.md` rules. Give each test entity a fixed prefix, and delete such entities at the start and at the end.
   Done when each row of the wave is `blocked`, or `tested` by a passing assertion on its own job. For paging, that is a result of the second page. After a full run, a list of the test target shows no entity with the prefix.
7. **Independent review.** A new agent that wrote none of the provider runs each check of `providers/skill/nicely-provider/review.md`. For each check, it reports the command, the count, and the file and line of each hit. "Looks fine" is not an answer. Fix each hit, then ask a new agent for the next review.
   Done when a review reports no hit without a reason.
8. **Definition of done.** Each job has a row, and each row of the chosen wave is `tested`. No code outside the client calls the tool. The last review is clean, and the test target holds no test entity. Report the count of verified jobs, and say "0 verified jobs" when none is `tested`. Report each `blocked` row with its error, because it keeps its wave open. A claim of done while one row of the wave is not `tested` is false.

## Extend, refresh, or review a provider

- To review a provider, run each check of `providers/skill/nicely-provider/review.md`, and report as it says
- To extend a provider, or to bring it to this bar, run those checks first. Rebuild the progress record from their results and from the current version of the tool. A row keeps its status only when the review passes it. Then continue from the first step that is not done
- To refresh a provider for a new version of its tool, follow `providers/skill/nicely-provider/refresh.md`
