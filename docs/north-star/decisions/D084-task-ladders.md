---
status: accepted
---

# D084 Give a task that several tools serve one command and a ladder

## Context

Pascal wants an agent to always offer the best path for a task, and the free path to a person who will not pay.
His own web search skill climbs four levels, from a free search to a semantic search that needs a key.
Editing a video or a photo will soon have as many tools.
A command and its manifest are what an agent reads through `ncly describe`, while the graph never leaves the repository.
Nicely can detect a mechanical failure, but only the agent can judge a thin result, so each decides what it can see.
A grant already records consent under [Grants](../../reference/contract/grants.md), so a ladder needs no new setting.

## Decision

Decided 2026-12-08 by Pascal.
Nicely orders its tools in four levels of one hierarchy, and each level has one home:

| Level | Example | Home |
|---|---|---|
| Collection | `web`, "I have a web page or a link" | The [tool graph](../../tool-graph/README.md) |
| Tool | Tavily, with its kind and its [access](../../glossary/01-taxonomy/distillation.md) | The tool graph |
| Task | Search the web, read a page as text | One command of a provider |
| Ladder | `ddgr`, then Tavily, then Brave Search, then Exa | The manifest of that command |

The graph records facts only, as [D079](D079-tool-graph.md) decides: which tool serves which collection, and what it asks of its user.
A ranking is a recommendation, so it never enters the graph.

Use each level as follows:

- A task that one tool serves stays a command of the provider named after that tool, as [D071](D071-tool-named-providers.md) decides. It has no ladder
- A task that two or more distilled tools serve gets one command, such as `ncly web search`. Its provider takes a one-word job name, as D071 allows for a first-party provider that spans several tools, such as `transcript`. That command declares a ladder
- A ladder lists its levels in order. Each level names one tool and calls the provider of that tool, so each key reaches only the provider that a human granted it to
- The command starts at the level that its task needs. Nicely climbs one level when a level is unavailable or fails mechanically: a missing provider, a missing grant, a refusal, or an empty result
- Nicely never judges whether a result is good enough. The answer names the next level and its command, and the agent decides whether to climb
- A grant is the consent to pay for its tool. A flag on each call caps the access of the levels that the call may use. So a person who will not pay stays on the free levels
- A level that runs out of credit gives a warning, and the command climbs. The agent offers the person a choice: add credit, or stay on the free levels

**Rejected.**
A ranking or a table of situations and tools in the graph, which D079 refuses and which no agent of a user reads.
A setting that prefers free or paid tools, because a ladder has more than two levels.
A ladder in the text of a skill, which no check reads and `ncly describe` cannot show.
A ladder that the agent climbs alone, which repeats the same rules in every agent.
A command that judges the quality of a result.

## Consequences

[COR-643](../../reference/ideas.md#core-ideas) holds the design of the manifest key, the flags, and the answers. The first ladder waits until two distilled tools serve one task.
