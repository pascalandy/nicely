---
id: XT-603
provider: "transcript on uv Python"
state: "Idea from D078. Revisit as the first prerequisite slice, before a second provider needs Python"
---

# XT-603 transcript on uv Python

`transcript` would run on the Python that `uv` manages, and would need no Python of the system.
Today, `providers/transcript/prepare.go` requires `python3`, and `providers/transcript/engine.go` passes `--no-python-downloads`.
[D078](../north-star/decisions/D078-install-with-consent.md) asks that Python always runs through `uv`.

The slice would be the first proof of D078 from end to end, on a fresh container.
The container holds `ncly`, `transcript`, and an agent that reads the bundled skills.
The user asks for a transcript and says yes once. The agent installs `uv` without sudo, then the transcript comes.

[COR-632](COR-632-provider-graph.md) would make `uv` the first foundational provider.
Windows waits until this slice passes on macOS and Linux, as D078 records.
