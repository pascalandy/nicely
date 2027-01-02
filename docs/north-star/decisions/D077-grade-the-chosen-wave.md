---
status: accepted
---

# D077 Grade a provider on the wave that the human chose

## Context

The 500 most-used tools include tools with hundreds of jobs.
A provider that waits for all of them never serves the first one.
One row for `POST /graphql`, or for `ffmpeg`, passed the old coverage check with one live test.
A Markdown table kept a state in prose, which [Build records](../../reference/contract/build-records.md) forbids.

## Decision

Decided 2026-12-06 by Pascal.
Revised 2026-12-07 by [D081](D081-distillation-first-runs.md), which adds the host to each job of an HTTP API that several hosts serve with different results.
A provider is done when each job of the wave that the human chose passes its live test.
The progress record still lists every job of the tool:

- Each subcommand of a CLI, and each method and path of an HTTP API
- Each flag-selected job of a CLI that its flags drive, such as `ffmpeg`
- Each query field and each mutation field of a GraphQL API

Step 8 of the `nicely-provider` skill reports the count of verified jobs, and says so when it is zero.

The progress record is `providers/<tool>/progress.toml`, a typed TOML record.
Each row holds its status, the tested version of the tool, its owner, its evidence, and its last failure.
[progress.md](../../../.agents/skills/distill-a-provider/progress.md) defines the record.
[jobs.md](../../../.agents/skills/distill-a-provider/review/jobs.md) holds its review checks, which run with `yq` and `jq`.
[COR-635](../../reference/ideas.md#core-ideas) would check the record in `just check`.

**Revises.** The first `nicely-provider` skill of [D073](D073-providers-in-the-repository.md).
Its operation index, `INDEX.md`, becomes the progress record, and a tool operation becomes a job.

**Rejected.** Done only when every job is tested, which no large tool reaches.
A wave that the agent chooses, which lets it keep the easy jobs.
A Go validator in the same change, which waits in COR-635.

## Consequences

A refresh compares a new version of the tool with the tested version of each row.
[refresh.md](../../../.agents/skills/distill-a-provider/refresh.md) gives its steps and its three verdicts.

A tool can have a gap in the handling of its own state, such as an exit 0 on a failure.
A provider absorbs the gap and never hides it, as [gaps.md](../../../.agents/skills/distill-a-provider/gaps.md) says.
A gap without a compensation blocks its row, except a prompt, whose row is out of scope.
