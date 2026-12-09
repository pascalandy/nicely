---
id: COR-643
core: "task ladders"
state: "Idea from D084. Revisit when two distilled tools serve one task"
---

# COR-643 task ladders

[D084](../north-star/decisions/D084-task-ladders.md) gives each task that several tools serve one command and a ladder.
This item holds the design of that ladder in the contract, so the first ladder starts from a reviewed shape.
Searching the web is the example, and its likely first pilot, because it has the most tools.
The tools below are candidates of the [tool graph](../tool-graph/graph.toml), under their names in the graph, and each level takes its access from the graph.
`ddgr` has no access in the graph yet, so the examples assume `open`, which its author must verify before the ladder ships.

## Shape

A provider named after a job, here `web`, has one command per task:

| Command | Task | Ladder |
|---|---|---|
| `ncly web search` | Find a fact or a page | 1 `ddgr`, 2 Tavily, 3 Brave Search, 4 Exa |
| `ncly web read` | Read one page as text | 1 `trafilatura`, 2 Firecrawl |

Walking a site and finding pages like an example have one tool each today, Firecrawl and Exa.
So they stay commands of the providers of those tools, as D084 decides, until a second tool serves them.

Each level calls the provider of its tool, such as `ncly tavily search`, as a nested call that [Grants](../north-star/contract/grants.md) covers.
That rule limits where a key may come from.
The inner call reads its key from the keychain, or from a variable that reached it.
A key that only the outer shell holds does not cross `web` unless a human also grants it to `web`.
A key that `fnox exec` exports is such a key.
So a ladder works with keys in the keychain, and the item must settle how a key from a secret store reaches a level.

## Flags

| Flag | Meaning |
|---|---|
| `--level <n>` | The level to start at. The default is the start level that the command declares |
| `--max-access open\|account\|paid` | The highest access that the call may use. A level above it is skipped. The default is `paid`, so a grant decides |
| `--tool <provider>` | Run only the level of this provider, by its slug. The command never climbs from it |

`--dry-run`, `--run-id`, and `--json` keep their meaning. A ladder with a paid level makes the command recorded.

## What an agent reads

`ncly describe "web search" --json` adds `ladder` to the command:

```json
{"path":"web search","effects":{"user_writes":false,"network":true,"paid":true},"ladder":[{"level":1,"tool":"ddgr","provider":"ddgr","access":"open"},{"level":2,"tool":"Tavily","provider":"tavily","access":"account","key":"tavily"},{"level":3,"tool":"Brave Search","provider":"brave","access":"paid","key":"brave"},{"level":4,"tool":"Exa","provider":"exa","access":"account","key":"exa"}]}
```

`ncly web status --json`, a [status command](../north-star/contract/status-command.md), says which level can run on this machine.
Core never sends `web` the keys of its levels, because a human granted them to the providers of those levels.
So the status command sees a missing grant, and never a missing key.
A level without a grant passes, because a person who will not pay never grants it, as for an optional key under [Grants](../north-star/contract/grants.md).
The report fails, with exit 78, only when no level can run:

```json
{"ok":true,"contract_version":1,"checks":[{"id":"web.level-1","component":"web","status":"pass","message":"Level 1, ddgr, can run."},{"id":"web.level-2","component":"web","status":"pass","message":"Level 2, Tavily, can run."},{"id":"web.level-3","component":"web","status":"pass","message":"Level 3, Brave Search, has no grant of the key brave, so the command skips it."},{"id":"web.level-4","component":"web","status":"pass","message":"Level 4, Exa, can run."}]}
```

The dry run lists each level that the call may reach, and the levels that it skips.
It reads no key, so it skips a level only for a missing grant, a missing provider, or an access above `--max-access`:

```json
{"ok":true,"contract_version":1,"dry_run":true,"plan":[{"key":"Mistral OCR pricing","steps":[{"id":"level-1","tool":"ddgr","action":"run"},{"id":"level-2","tool":"Tavily","action":"run"},{"id":"level-3","tool":"Brave Search","action":"skip","code":"KEY_NOT_GRANTED"},{"id":"level-4","tool":"Exa","action":"run"}],"effects":{"user_writes":false,"network":true,"paid":false}}],"pending_checks":[{"id":"auth.tavily","message":"Authentication is checked only during execution."},{"id":"auth.exa","message":"Authentication is checked only during execution."}]}
```

The answer names the level that answered, and each attempt before it:

```json
{"ok":true,"contract_version":1,"run_id":"q-42","level":4,"tool":"Exa","attempts":[{"level":1,"tool":"ddgr","outcome":"empty"},{"level":2,"tool":"Tavily","outcome":"failed","code":"CREDIT_EXHAUSTED"},{"level":3,"tool":"Brave Search","outcome":"skipped","code":"KEY_NOT_GRANTED"},{"level":4,"tool":"Exa","outcome":"ok"}],"hits":[{"title":"…","url":"https://example.com/…","snippet":"…"}],"warnings":[{"code":"<new warning>","message":"Tavily has not enough credit for this request.","hint":"Add credit to the Tavily account, or rerun with --max-access open"}],"higher":null}
```

When a level answers and a higher one exists, `higher` names it with the command that climbs:

```json
"higher":{"level":3,"tool":"Brave Search","access":"paid","next":["ncly","web","search","--query","Mistral OCR pricing","--level","3"]}
```

When every level from the start level ran and found nothing, the command succeeds with empty `hits`.
When no level found a result because a human limit stopped a level, the command exits 78 with a new code.
Such a limit is `--max-access`, a missing grant, or an account out of credit. The code is proposed as `LADDER_EXHAUSTED`:

```json
{"ok":false,"contract_version":1,"run_id":"q-43","attempts":[{"level":1,"tool":"ddgr","outcome":"empty"},{"level":2,"tool":"Tavily","outcome":"skipped"},{"level":3,"tool":"Brave Search","outcome":"skipped"},{"level":4,"tool":"Exa","outcome":"skipped"}],"errors":[{"code":"<new code>","message":"No free level found a result.","hint":"Level 2, Tavily, needs an account. Rerun without --max-access open to use it"}]}
```

## Who decides

| Situation | Who | How |
|---|---|---|
| A missing provider or grant, a refusal, an empty result | Nicely | Climbs one level and records it in `attempts` |
| A level out of credit | Nicely, then the person | Climbs, and adds a warning. The agent offers to add credit or to stay on the free levels |
| A thin result | The agent | Runs `higher.next` |
| Whether to pay | The person | Grants a key once, or caps one call with `--max-access` |

## Contract changes

- The manifest key `ladder` of a command. Each level names its tool and the slug of its provider
- A repository check, not core, so each level names a tool of the tool graph
- The flags `--level`, `--max-access`, and `--tool`
- The answer keys `level`, `tool`, `attempts`, `hits`, and `higher`. The hits are not `results`, which the contract keeps for the items of a batch
- The dry-run action `skip`, and the keys `tool` and `code` of a step
- A plan item without `output` or `output_dir`, for a command that writes no file
- How a key from a secret store reaches a level, through the nested call
- How a ladder learns which levels have a grant without reading a key, for its status command and its dry run
- A warning code for a level out of credit, because `CREDIT_EXHAUSTED` is an error code and the two tables stay apart
- Nested recorded calls, which [COR-621](COR-621-resume-sdk.md) settles. A paid level whose outcome is unknown stops the climb, so a retry never hides a second charge
- A new error of exit 78 for a ladder that a human limit stopped, proposed as `LADDER_EXHAUSTED`, ranked after `CREDIT_EXHAUSTED`
