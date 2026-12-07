---
id: COR-636
core: "upstream scan"
state: "Idea from D077. Revisit when two providers hold a progress record"
---

# COR-636 upstream scan

A recipe for the maintainer would list each provider whose tool has a newer release than its tested range.
It would read the `tool_version` of each `tested` row of `providers/<tool>/progress.toml`.
It would compare the newest one with the latest release of the tool.

The recipe is no command of `ncly`, and no end user runs it.
It uses the network, so it runs only on request, as `--live` does.

Pascal would run it each week, then start a refresh of each listed provider.
[refresh.md](../../providers/skill/nicely-provider/refresh.md) gives the steps of a refresh, one pull request per provider.
