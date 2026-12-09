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

Version 1 distills CLIs and HTTP APIs, GraphQL included. The source of an HTTP API is its OpenAPI documents, plus each operation that only its docs show. MCP servers come in version 2, and computer use later. For another kind of tool, or for OAuth with a refresh token that rotates, stop and tell the human.

## Rules of every step

- Work in a worktree of the Nicely repository. Each path below starts at its root. The provider lives in `providers/<tool>/`, one folder per tool
- Name the provider after its tool, in one lowercase word, such as `jellyfin` or `mlc`. Its manifest sets `domain = "<tool>"` and no `name`, and its own codes start with `<TOOL>_`. This name wins over "Neither part names the wrapped tool" in `docs/north-star/contract/provider-identity.md` until the contract follows it
- `providers/skill/nicely-provider/rules.md` holds the rules of the code, the records, the errors, the tests, and the skill. Read it before step 2
- A key never enters the repository, a flag, or a log. Declare it in `requires.keys`. The human stores and grants it, as `ncly skill view nicely-auth` says
- The live tool and its docs are the only sources. A former run of the same provider, on any branch, is no source
- The prompt of "Distill a tool into a provider" in `README.md` holds the answers of the human. `Jobs` names the first wave in their words, and `all`, or no `Jobs` line, means each row in scope. `Consent` lets you install a missing program without sudo. It also lets you test the read-only jobs of a service without a sandbox, within its published limits
- Ask no question while a step can continue. A step may need what only the human can give, such as a key grant, a sandbox, or a login. Then do each step that does not need it. Then end the run with the final message of step 8

## Steps

Do the steps in order, and copy their titles as a checklist. Before you tick a step, run each check of its "Done when". Under its title, write each command that you ran and its result, one line each, such as `ncly describe jq --json: exit 0, 12 commands`. A name of checks, such as "sections 2 and 3 of review.md", is no command. Give the counts of the progress record per status in each report.

1. **Access, a test target, and the tools.** `providers/skill/nicely-provider/prerequisites.md` gives the tools of the steps, the branch of each kind of access, and the test target. A test target is a sandbox server, a test library, or a scratch folder that live tests may change. For a tool that works on local files, create the scratch folder yourself. The test target is never production, except for a service without a sandbox, under `Consent`. Until access comes, do steps 2 to 5, then mark each row of the wave `blocked` with what is missing.
   Done when each tool of the steps answers its version check. The test target and access work, or the final message names what is missing.
2. **The machine contract.** For a CLI, read its `--help` tree, its manual page, its `--json` output, and its exit codes. For an HTTP API, read its OpenAPI documents or its GraphQL schema, and each page of its docs. Find each gap that `providers/skill/nicely-provider/gaps.md` lists. Record each fact in `providers/<tool>/intake.toml`, as "The intake record" of `docs/north-star/contract/build-records.md` says. Run only experiments that neither write nor bill, on the test target.
   Done when the intake names each part of the source that it read, and each `sourced` fact cites a source and a revision that exist.
3. **The progress record.** Write the progress record, with a row for each job of the source. One row for `POST /graphql`, or for an executable that its flags drive, is never enough. Each row is `command`, `internal`, or `out-of-scope` with its reason. The first wave holds the jobs that `Jobs` names, and its `chosen` quotes that line. The human narrows the scope and chooses each wave, never you, and cost is no reason.
   Done when the checks of `providers/skill/nicely-provider/review/jobs.md` give no hit. Its section "The commands" waits for step 5.
4. **The client and the error map.** Make one typed client for the jobs of the wave. Generate it from the document or the schema, or write one function per row. For a CLI, write the one module that runs it. Handlers call the client, never the tool. In the client only, map each exit code, stderr pattern, and HTTP status of the tool to one Nicely code, as the rules say.
   Done when a read through the client answers from the test target, unless access is missing. Each row of the map cites its intake fact or its live test. The checks of sections 2 and 3 of `providers/skill/nicely-provider/review.md` give no hit.
5. **The manifest and the commands.** Build the chosen wave, one resource at a time. Give each row of the wave a command, alone or composed with other rows. Declare its effects, its result schema unless the result is `text`, and `requires.keys`. Declare each program as `providers/skill/nicely-provider/prerequisites.md` says, so a machine without it answers `PREREQ_MISSING` and names its fix. A command that writes or bills gets `modes.dry_run`, whose answer gives `pending_checks`. A write observes the state through the client, creates what is missing, and changes only what differs. Before a command that creates, deletes, overwrites, bills, or starts a job that ends later, read `providers/skill/nicely-provider/effects.md`. Each message and hint lives in `locales/en.toml`. Write the skill of the provider as the rules say, then run `just install <tool>`. Mark each row whose command runs `implemented`. A row whose key the human has not granted stays `blocked`, with the missing grant.
   Done when `ncly describe <tool> --json` exits 0 and lists the command of each `command` row of the wave.
6. **Live tests.** Before you grade a row, confirm through `ncly` that each granted key reaches the test target. For each row of the wave, run the real `ncly` command against the test target. Cover each failure path, which asserts its code and its exit. Cover create, update, and a repeat that changes nothing only for the operations that the tool has, so a read-only tool has none. Run a recorded command twice with the same `--run-id`, and verify that no second paid step starts. Name each live test `TestLive<Job>`. It runs only when `NCLY_TEST_TARGET` names the test target, so `just check` stays offline. After three fix rounds on one row that the tool blocks, mark the row `blocked` with the exact error. A gap without a compensation blocks its row too, never a success, as `providers/skill/nicely-provider/gaps.md` rules. Give each test entity a fixed prefix, and delete such entities at the start and at the end.
   Done when each row of the wave is `blocked`, or `tested` by a passing assertion on its own job. For paging, that is a result of the second page. After a full run, a list of the test target shows no entity with the prefix.
7. **Independent review.** A new agent that wrote none of the provider runs each check of `providers/skill/nicely-provider/review.md`. For each check, it reports the command, the count, and the file and line of each hit. "Looks fine" is not an answer. Fix each hit, then ask a new agent for the next review.
   Done when a review reports no hit without a reason. After a third review with a hit, the final message lists each open hit.
8. **Definition of done.** Each job has a row, and each row of the chosen wave is `tested`. No code outside the client calls the tool. The last review is clean, and the test target holds no test entity. The tool graph, `docs/tool-graph/graph.toml`, marks the tool `distilled` when it lists the tool. The description of `skills/use-nicely/SKILL.md` names the jobs of the provider. A claim of done while one row of the wave is not `tested` is false. End each run with one final message. It gives the count of each status, zeros included, and the count of verified jobs, or "0 verified jobs" when none is `tested`. It lists each `blocked` row with its error, because it keeps its wave open, and each `out-of-scope` row with its reason. It ends with each action that only the human can take, such as `ncly auth grant <service> <tool>`, with its exact command. With none, it ends with "No action is left for you".

## Extend, refresh, or review a provider

- To review a provider, run each check of `providers/skill/nicely-provider/review.md`, and report as it says
- To extend a provider, or to bring it to this bar, run those checks first. Rebuild the progress record from their results and from the current version of the tool. A row keeps its status only when the review passes it. Then continue from the first step that is not done
- To refresh a provider for a new version of its tool, follow `providers/skill/nicely-provider/refresh.md`
