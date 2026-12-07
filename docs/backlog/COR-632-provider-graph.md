---
id: COR-632
core: "provider dependency graph"
state: "Idea from D078. Revisit before a second provider needs uv, or with the first foundational provider"
---

# COR-632 provider dependency graph

Each prerequisite would be a provider, as [D078](../north-star/decisions/D078-install-with-consent.md) decides.
A foundational tool, such as `uv`, `pnpm`, `go`, `bun`, or `node`, would be distilled like any other tool.
Its install, its update, and its status would be jobs of its provider.

The item would settle the design that D078 leaves open:

- Edges: how a manifest names a dependency on another provider
- Closure: every provider that one job needs, such as "convert a video"
- Order: each provider installs after the providers that it needs
- Cycles: Nicely refuses a graph that has one
- Current: a version within the range that the provider tested, checked locally, and the latest release only under `--live`
- Root: a bootstrap without sudo for the providers that no other provider installs
- First providers: `uv` first, because `transcript` needs it

Two rules of D078 bound the design:

- A foundational provider declares first the official installer of its tool that needs no sudo. The package manager of the system is a fallback, and sudo stays with the human
- Nicely never becomes a package manager. A foundational provider wraps the installer of its tool, and never resolves versions itself

Until then, a provider declares each program in `[programs.<name>]` of its manifest.
[COR-633](COR-633-install-class.md) holds the class of an install command, which this graph may replace for the programs that a provider owns.
