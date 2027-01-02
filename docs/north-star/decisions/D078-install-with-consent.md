---
status: accepted
---

# D078 Install prerequisites with the end user's consent

## Context

The mission test of [D073](D073-providers-in-the-repository.md) is a user who knows no tool.
On a new machine, that user says "use Nicely to convert a video".
A hint that the agent only relays stops that user at the first missing program.

## Decision

Decided 2026-12-06 by Pascal.
The end user never sees a setup step or a verb of `ncly`.
The agent handles each prerequisite, and it starts from the command that the request needs.
Nicely gets no `ncly setup` command.

When a command lacks prerequisites, the agent does three things:

1. It lists them to the end user in plain words, and asks once
2. After a yes, it runs each install command that needs no sudo, and says "prerequisite 2 of 3"
3. It repeats the command that the request needs
## Prerequisites are providers

A foundational tool, such as `uv`, `pnpm`, `go`, or `bun`, is distilled like any other tool.
So the prerequisites of a job are the closure of a dependency graph of providers.
That graph has no cycle.

- A foundational provider declares first the official installer of its tool that needs no sudo
- The package manager of the system is a fallback, and sudo stays with the human
- Nicely never becomes a package manager. A foundational provider wraps the installer of its tool, and never resolves versions itself
- A prerequisite is current when its version is within the range that its provider tested. A local check decides it
- A check against the latest release runs only under `--live`, as [D011](D011-local-checks.md) keeps local checks by default

This decision does not settle the design of the graph.
[COR-632](../../reference/ideas.md#core-ideas) holds it: how a manifest names a dependency on another provider, the order of installs, and the full rule of current.

Windows stays out of scope, as [Vision](../2-vision.md) says.
It waits until a first prerequisite slice passes on macOS and Linux.
[XT-603](../../reference/ideas.md#provider-ideas) would be that slice.

**Revises.** [Principle 6](../3-principles.md#6-check-everything-and-install-only-with-consent) and [D011](D011-local-checks.md): doctor still installs nothing, and an agent may apply a fix with consent.
[Output](../../reference/contract/output.md) and [Exit codes](../../reference/contract/exit-codes.md): after exit 78, an agent may run the `next` of `PREREQ_MISSING` that needs no sudo.

**Rejected.** `ncly setup`, a verb that the end user would have to learn.
An install inside doctor, which D011 rejects.
An install with sudo by the agent, which gives an agent the rights of the system.
A system Python, which differs on each machine.

## Consequences

Sudo, a key grant, and a login stay with the human.
`ncly doctor` stays read-only.
The bundled `nicely-providers` skill teaches these steps.

Python always runs through `uv`.
An ephemeral runner, such as `uvx`, `npx`, or `pnpm dlx`, runs a package only at an exact version.
A check without the network says whether that package is ready.
