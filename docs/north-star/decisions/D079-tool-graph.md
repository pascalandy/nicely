---
status: accepted
---

# D079 Keep the tool graph in one TOML file

## Context

Pascal wants the whole graph readable in one place.
An agent reads a file of the repository without a network call, and a pull request reviews each change of scope.
TOML is the data language of the repository, and it allows comments.
A table keyed by name makes TOML itself refuse a collection or a tool that appears twice.
A name is enough for an edge, and the check proves that each edge reaches a node and that no install chain loops.
Pascal added `access` on 2026-12-08: a person who will not pay must find the free tool before the paid one.
A kind does not say it, because a web service can be open, such as Open-Meteo, and a paid one needs a key.

## Decision

Decided 2026-12-06 by Pascal, for [Epic #520](https://github.com/pascalandy/nicely/issues/520).
Nicely keeps one official record of each tool that it could distill, and of each tool that a provider distills.
That record is the [tool graph](../../tool-graph/README.md), the one file `docs/tool-graph/graph.toml`.

- Its nodes are collections, tools, and providers, and a table keyed by name holds each collection and each tool
- The `collections` key of a tool names the collections that it serves, its main collection first
- The `status` key of a tool is `candidate` or `distilled`, and a distilled tool names its `provider`
- The `install` tables of a tool say how it gets onto macOS and Linux, and `with` names the tool that installs it
- The `access` key of a tool says whether it answers anyone, needs a free account, or needs a payment method

The graph records scope and state only: it holds no plan, no rank, and no priority.
The tool graph is not the dependency graph of providers that [D078](D078-install-with-consent.md) names.
[COR-632](../../reference/ideas.md#core-ideas) holds the design of that graph.
An install says how a tool gets onto a system, and D078 decides who runs its command.

**Rejected.** One file per collection, which spreads the graph over 37 files.
JSON, which allows no comment and is not the data language of the repository.
CSV, which needs a second syntax for a list in a cell, and a second file for the collections.
Issues as the source of truth, which no check reads and no pull request reviews.
A rendered diagram as the source, which no check reads and no agent edits by key.

## Consequences

Epic #520 and its 37 collection issues held this record first, and each collection names its issue.
The issues now follow the graph: `just tool-issues` renders each body from it, and changes GitHub only with `--write`.

`just tool-graph` checks the file and shows it, and `just check` runs the same check through `just test`.
The file is exempt from the size limit of `just limits`, whose rules name it.
An install or an access enters the graph only after its author verifies it, never from memory.
The install of `brew` is the command that brew.sh shows, and it is the root of each install chain of macOS.

The check looks for no folder under `providers/` for a `provider` name.
The providers `video` and `image` still live in their own repositories.
