---
id: COR-643
core: "task ladders"
state: "Idea from D082. Revisit when two distilled tools serve one task"
---

# COR-643 task ladders

[D082](../north-star/decisions/D082-task-ladders.md) gives each task that several tools serve one command and a ladder.
This item holds the design of that ladder in the contract, so the first ladder starts from a reviewed shape.
Searching the web is the example, and its likely first pilot, because it has the most tools.
The tools below are candidates of the [tool graph](../tool-graph/graph.toml), and their access comes from the graph.

## Shape

A provider named after a job, here `web`, has one command per task:

| Command | Task | Ladder |
|---|---|---|
| `ncly web search` | Find a fact or a page | 1 `ddgr`, 2 Tavily, 3 Brave Search, 4 Exa |
| `ncly web read` | Read one page as text | 1 `trafilatura`, 2 Firecrawl |
| `ncly web crawl` | Walk a site | 1 Firecrawl |
| `ncly web discover` | Find things like an example | 1 Exa |

A command with one level still declares its ladder, so a second tool joins it without a new command.
Each level calls the provider of its tool, such as `ncly tavily search`, as a nested call that [Grants](../north-star/contract/grants.md) already covers.

## Flags

| Flag | Meaning |
|---|---|
| `--level <n>` | The level to start at. The default is the start level that the command declares |
| `--max-access open\|account\|paid` | The highest access that the call may use. A level above it is skipped. The default is `paid`, so a grant decides |
| `--tool <name>` | Run one level only. The command never climbs from it |

`--dry-run`, `--run-id`, and `--json` keep their meaning. A ladder with a paid level makes the command recorded.

## What an agent reads

`ncly describe "web search" --json` adds `ladder` to the command:

```json
{"path":"web search","effects":{"user_writes":false,"network":true,"paid":true},"ladder":[{"level":1,"tool":"ddgr","access":"open"},{"level":2,"tool":"tavily","access":"account","key":"tavily"},{"level":3,"tool":"brave","access":"paid","key":"brave"},{"level":4,"tool":"exa","access":"account","key":"exa"}]}
```

`ncly web status --json`, a [status command](../north-star/contract/status-command.md), says which level can run on this machine:

```json
{"ok":true,"contract_version":1,"checks":[{"id":"level.1","tool":"ddgr","status":"ok"},{"id":"level.2","tool":"tavily","status":"ok"},{"id":"level.3","tool":"brave","status":"fail","code":"AUTH_MISSING","next":["ncly","auth","login","brave"]},{"id":"level.4","tool":"exa","status":"fail","code":"KEY_NOT_GRANTED","next":["ncly","auth","grant","exa","exa"]}]}
```

The dry run lists each level that the call may reach, with its effects, and the levels that it skips:

```json
{"ok":true,"contract_version":1,"dry_run":true,"plan":[{"key":"Mistral OCR pricing","steps":[{"id":"level.1","tool":"ddgr","action":"run","effects":{"paid":false}},{"id":"level.2","tool":"tavily","action":"run","effects":{"paid":false}},{"id":"level.3","tool":"brave","action":"skip","code":"AUTH_MISSING"}]}],"pending_checks":[{"id":"auth.tavily","message":"Authentication is checked only during execution."}]}
```

The answer names the level that answered, and each attempt before it:

```json
{"ok":true,"contract_version":1,"run_id":"q-42","level":4,"tool":"exa","attempts":[{"level":1,"tool":"ddgr","outcome":"empty"},{"level":2,"tool":"tavily","outcome":"failed","code":"CREDIT_EXHAUSTED"},{"level":3,"tool":"brave","outcome":"skipped","code":"AUTH_MISSING"},{"level":4,"tool":"exa","outcome":"ok"}],"results":[{"title":"…","url":"https://example.com/…","snippet":"…"}],"warnings":[{"code":"CREDIT_EXHAUSTED","message":"Tavily has no credit left.","hint":"Add credit to the Tavily account, or rerun with --max-access open"}],"higher":null}
```

When a level answers and a higher one exists, `higher` names it with the command that climbs:

```json
"higher":{"level":3,"tool":"brave","access":"paid","next":["ncly","web","search","--query","Mistral OCR pricing","--level","3"]}
```

When no level that the call may use finds a result, the command exits 78 with a new code, proposed as `LADDER_EXHAUSTED`:

```json
{"ok":false,"contract_version":1,"errors":[{"code":"<new code>","message":"No free level found a result.","hint":"Level 2, Tavily, needs an account. Rerun without --max-access open to use it"}]}
```

## Who decides

| Situation | Who | How |
|---|---|---|
| A missing provider or grant, a refusal, an empty result | Nicely | Climbs one level and records it in `attempts` |
| A level out of credit | Nicely, then the person | Climbs, and adds the `CREDIT_EXHAUSTED` warning. The agent offers to add credit or to stay on the free levels |
| A thin result | The agent | Runs `higher.next` |
| Whether to pay | The person | Grants a key once, or caps one call with `--max-access` |

## Contract changes

- The manifest key `ladder` of a command, and its check against the tool graph, so each level names a tool of the graph
- The flags `--level`, `--max-access`, and `--tool`
- The answer keys `level`, `tool`, `attempts`, and `higher`
- The dry-run action `skip`, and the key `tool` of a step
- A new error of exit 78 for a ladder that finds no result, proposed as `LADDER_EXHAUSTED`
