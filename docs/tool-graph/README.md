# Tool graph

This folder answers one question: which tools could Nicely distill, which are distilled, and how does each one install?
[graph.toml](graph.toml) is the whole answer, in one file.
[D079](../explanation/decisions/D079-tool-graph.md) records why.
The [glossary](../glossary/01-taxonomy/distillation.md) defines tool graph, collection, candidate, and access.

The graph records scope and state only.
It holds no plan, no rank, and no priority.
The order of the tools in the file is not a ranking.

## From the graph to a command

The graph holds collections and tools. A task and its ladder live in a provider, as [D084](../explanation/decisions/D084-task-ladders.md) decides:

- A task that one tool serves stays a command of the provider named after that tool
- A task that two or more distilled tools serve gets one command and a ladder, which orders those tools
- The graph never ranks a tool, so a ladder is the only place where an order appears

## See the graph

`just tool-graph` checks the file, then counts the tools by status, by kind, by access, and by install chain.
`just tool-graph <tool>` prints the install chain of one tool on each platform, one tool per line.
A tool of kind `os` without an install prints no platform, because the graph does not say on which system it ships.
A tool of kind `api` without an install prints that it is a web service.
Both read the file and write nothing. `just check` runs the same check through `just test`.

## Issues follow the graph

Epic #520 and one issue per collection show the graph on GitHub.
`just tool-issues` renders each body from the graph and names each issue that differs.
It changes nothing on GitHub, and `--diff` prints the lines that differ.

`just tool-issues --write` updates each issue that differs.
A second run changes nothing.
It creates no issue and never writes the file.
For a new collection, create the issue under Epic #520, then add its number as the key `issue`.

A tool appears in the issue of its main collection only.
Each issue ends with the section [How to read the evidence](#how-to-read-the-evidence) of this file.

## Nodes and edges

| Node | Table |
|---|---|
| Collection | `[collection.<id>]` |
| Tool | `[tool.<name>]`, with quotes around a name that holds a dot or a space |
| Provider | A name under `provider` |

| Edge | Key of the tool |
|---|---|
| A tool serves collections | `collections`, whose first entry is its main collection |
| A provider distills a tool | `provider`, with `status = "distilled"` |
| A tool installs with another tool | `with`, under `install.macos` or `install.linux` |

TOML refuses a table that appears twice, so each ID and each name is unique.

## Format

A collection ID is one everyday word for the thing that a person holds.
It passes the test "I have a ___ and I want to ...".

| Key of a collection | Value |
|---|---|
| `label` | The name that a person reads |
| `have` | The end of the sentence "I have ..." |
| `asks` | What a person asks for |
| `issue` | The number of the collection's GitHub issue. Leave it out until the issue exists |
| `notes` | What a reader must know about the collection, or `[]` |

| Key of a tool | Value |
|---|---|
| `kind` | `cli`, `api`, or `os` |
| `executable` | Optional, for a `cli` only. The name of the program, when it differs from the name of the tool, such as `magick` for `imagemagick`. `just distill start` reads it, so write it before the start |
| `collections` | The IDs of the collections that the tool serves, the main one first |
| `evidence` | Why the tool is here, in the marks below |
| `status` | `candidate` while no provider distills the tool, then `distilled` |
| `external` | Set to `true` only for a distilled tool whose provider manifest lives outside this repository |
| `provider` | The name of the provider. Required for a distilled tool, and refused for a candidate |
| `access` | Optional. What the tool asks of the person who uses it, in the values below |
| `install` | Optional. How the tool gets onto a machine, in one table per platform |

An access says what a person needs before the tool answers.
The skill of a provider carries it to an agent, which reads no graph, so the agent can offer a free tool first:

| Value of `access` | Meaning |
|---|---|
| `open` | The tool answers without an account and without a key |
| `account` | The tool needs an account, a key, or the login of a server of the person. A free plan with no end date and no payment method serves its main collection |
| `paid` | The tool needs a payment method or a paid plan before it serves its main collection. A trial or a monthly credit may come first |

Write an access only after you verify it on the pricing page or in the documentation of the tool, never from memory.
A tool without an access is unknown, not free, and `just tool-graph` counts it as unknown.
When the tool offers several plans, its access is the cheapest plan that serves its main collection.
The first accesses come from the pricing pages and documentation read on 2026-12-08.

A table `[tool.<name>.install.macos]` or `[tool.<name>.install.linux]` holds two keys:

| Key of an install | Value |
|---|---|
| `command` | The command that installs the tool |
| `with` | The tool that runs the command, such as `brew`. A root has none |

Follow `with` from a tool to walk its install chain.
The chain ends at a root: a tool of kind `os` that has no install on the platform, or an install without `with`.
Omarchy, which is based on Arch, is the reference Linux.

Write an install only after you verify it, never from memory.
A tool without an install is unknown, not wrong.
The first installs come from three checks of 2026-12-06:

- `macos`: the evidence gives a Homebrew count, and the formula is in Homebrew core
- `brew` on `macos`: the command that brew.sh shows
- `linux`: `pacman -Si <package>` finds the package on Omarchy

## How to read the evidence

| Mark | Meaning |
|---|---|
| `brew N (#rank)` | Homebrew install-on-request events over 365 days, ending 2026-12-06, with the rank when the source gave it |
| `raycast N (name)` | Downloads of that Raycast Store extension. It measures demand for the task, not use of this tool |
| `menu` | A converter site offers the task on its menu |
| `list` | Named in `agarrharr/awesome-cli-apps` or `toolleeo/awesome-cli-apps-in-a-csv` |
| `provider` | A Nicely provider already wraps it |
| `used` | The maintainer uses it today through an agent skill, outside Nicely |
| `unverified` | Named from the agent's memory. Confirm that it exists and is maintained before it is prioritized |

Access: `open` needs no account, `account` needs a free account or key, `paid` needs a payment method, and `unknown` is not verified yet.

Kinds: `cli` is a command-line program, `api` is a web service, and `os` is a command or an application that ships with macOS or Linux.
