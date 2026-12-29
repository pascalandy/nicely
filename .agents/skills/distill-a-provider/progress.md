# The progress record

`providers/<tool>/progress.toml` holds mutable job state. Prose never holds a state.
[Distillation records](../../../docs/reference/contract/distillation-records.md) separates versioned inventory facts, frozen selections, and progress.
Its [examples](../../../docs/reference/contract/distillation-examples.md) retain full and restricted requests, including selected internal jobs.
The example below describes the legacy format. Historical files retain it until migration.
A key that neither format defines is an error.

```toml
skill = "<full SHA>"

[[waves]]
id = 1
chosen = "Start with the audio of a video."

[[jobs]]
id = "audio-extract"
source = "ffmpeg"
flags = ["-vn"]
class = "command"
command = "ffmpeg audio extract"
wave = 1
status = "tested"
tool_version = "7.1.1"
owner = "agent B"
evidence = "providers/ffmpeg/live_test.go:88"

[[jobs]]
id = "issue-create"
source = "Mutation.createIssue"
class = "command"
wave = 1
status = "blocked"
owner = "the human"
last_failure = "403 Forbidden: the key lacks the scope write"
```

## Keys

| Key | Meaning | Required for |
|---|---|---|
| `format_version`, `contract_version` | Integer versions from [Distillation records](../../../docs/reference/contract/distillation-records.md#versions-and-files) | Versioned records |
| `selection_sha256` | Digest of the independently approved selection | Versioned progress |
| `skill` | The SHA that `git log -1 --format=%H -- .agents/skills/distill-a-provider` prints when you write the record | The record |
| `waves` | Legacy wave decisions. Versioned records keep them in `selection.toml` | Legacy records |
| `id` | The name of the job, unique, in lowercase words joined by `-` | Each row |
| `source` | The job as [its source](#the-source-of-a-job) names it | Each row |
| `flags` | The flags of a flag-selected job, in the order of the call | A flag-selected job |
| `class` | `command`, or `internal` for a job that only other jobs use | Each row but an `out-of-scope` one |
| `command` | The command path that exposes the job, alone or composed with other rows | The class `command`, once `implemented` or `tested` |
| `use` | The use of the job, such as paging | The class `internal` |
| `wave` | The `id` of the wave that holds the job | Each row but a `missing` or `out-of-scope` one |
| `status` | One of [the statuses](#statuses) | Each row |
| `tool_version` | The newest version of the tool that the live test of the row passed against. For an HTTP API without a version, the revision of its source document | `tested` |
| `owner` | The session or the person that acts next on the row | `implemented`, `tested`, and `blocked` |
| `evidence` | Stable live assertion link (`live.json#<job>` or `live:<id1>,<id2>`) for versioned progress, or file and line for legacy records | `tested` |
| `last_failure` | The exact error of the last live test that failed, or the missing access or sandbox. A `tested` row has none | `blocked` |
| `gap` | The name of the gap of `.agents/skills/distill-a-provider/gaps.md` that blocks the row | A row that a gap blocks |
| `reason` | `deprecated`, `duplicate`, `interactive`, `tool-upkeep`, or `excluded-by-human` | `out-of-scope` |
| `quote` | The words of the human that excluded the job | The reason `excluded-by-human` |

A legacy wave is verified when each of its jobs is `tested`.
Versioned progress rows cite active `live.json` assertions with `live.json#<job>` or `live:<id1>,<id2>`.
Versioned completion compares every expected ID with current progress and evidence, as [Distillation records](../../../docs/reference/contract/distillation-records.md#progress-and-completion) requires.
Only the human moves a job to another wave.

`tool-upkeep` is the upkeep of the installation of the tool itself, such as its own update. The help, the licence notice, and the shell completion of the tool are `tool-upkeep` too. It never fits a foundational tool, which other providers need, such as `uv`, `pnpm`, `go`, or `bun`. Its install, its update, and its status are jobs in scope.

## The source of a job

| Source | A job is | `source` reads as |
|---|---|---|
| The `--help` tree of a CLI | One command path | `remote add`, or the name of an executable without a subcommand |
| An OpenAPI document | One method and path. When several hosts give different results for one method and path, each of those jobs holds its host before the path. The host is the first URL of its `servers` | `GET /items`, or `GET https://a.example.com/items` and `GET https://b.example.com/items` for such hosts |
| A GraphQL schema | One field of the query type or of the mutation type | `Query.viewer`, or `Mutation.createIssue` |
| A page of the docs | One operation that no document holds | `GET https://a.example.com/items`, with the host when several hosts share the path |
| A flag-driven command path | One flag-selected job | The command path, with `flags` |

The tool is the executable that the human names, and each other executable of its package is another tool. An operation that answers but that the current docs no longer show is `out-of-scope` with `deprecated`. The route that carries GraphQL, such as `POST /graphql`, is no job. A command path is flag-driven when its flags select different results, and always when the executable has no subcommand.
Versioned records map documented calls through [inventory coverage](../../../docs/reference/contract/distillation-records.md#inventory), including variants and parameters of one job.
The following per-call progress-row requirements apply only to legacy records:

- Each call that the manual or the help shows has a row. So the path has two rows or more, and none without `flags`
- The call without a flag has a row with `flags = []`, when it gives a result
- Each flag of the help is in the `flags` of at least one row. A flag that tunes each job gets an `internal` row
- The pair of `source` and `flags` is unique

## A task that another tool serves

A job may serve a task that another distilled tool already serves, such as searching the web.
The final message names that task.
The task then needs one command and a ladder, as [D084](../../../docs/explanation/decisions/D084-task-ladders.md) decides.
Still finish the provider of your tool, because each level of the ladder calls it. The ladder itself waits for [COR-643](../../../docs/reference/ideas.md#core-ideas).

## Statuses

- `missing`: no command exposes the job yet
- `implemented`: a command exposes the job, and no live test passed yet
- `tested`: a live test of the job passes against the real tool
- `blocked`: the tool, a missing access, or a missing sandbox stops the job, and `last_failure` holds the exact error or what is missing
- `out-of-scope`: the job gets no command, for the `reason` of the row
