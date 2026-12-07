---
id: COR-633
core: "install class"
state: "Idea from D078. Revisit when an agent misjudges an install command from its words"
---

# COR-633 install class

The manifest would give each install command a class: `user`, or `needs_human`.
An agent would run a `user` command once the end user agrees, and relay a `needs_human` one.
Doctor would then offer a `user` command first, where the machine has one.
Today, an agent judges each `next` from its words, as the bundled `nicely-providers` skill says. A command that holds `sudo`, or that it cannot judge, stays with the human.

One `PREREQ_MISSING` answer of a command would also list every missing prerequisite at once.
Today, preparation answers the first one, and an agent calls `ncly doctor <slug>` to list them all.

[D078](../north-star/decisions/D078-install-with-consent.md) decides who installs.
[COR-632](COR-632-provider-graph.md) may replace this class for each program that a foundational provider owns.
