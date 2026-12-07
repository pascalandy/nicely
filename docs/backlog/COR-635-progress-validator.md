---
id: COR-635
core: "progress record validator"
state: "Idea from D077. Revisit when the first pilot of D073 writes a progress record"
---

# COR-635 progress record validator

`just check` would refuse a `providers/<tool>/progress.toml` that breaks its definition.
It would check the keys, their TOML types, the statuses, the fields that each status asks, the waves, and the rows of a flag-driven path.

Today, [progress.md](../../providers/skill/nicely-provider/progress.md) defines the record in prose.
A reviewer runs the checks of [jobs.md](../../providers/skill/nicely-provider/review/jobs.md) with `yq` and `jq`.
A check in Go would run on each commit, with no reader of TOML to install.

It would check the form of each `id` too, which progress.md sets to lowercase words joined by `-`.
On `dca6b5c2`, the three record checks of jobs.md print nothing for a row whose `id` is `Audio Extract`.
They check only that each `id` is a unique string.

[D077](../north-star/decisions/D077-grade-the-chosen-wave.md) defers this validator, because it needs Go code.
