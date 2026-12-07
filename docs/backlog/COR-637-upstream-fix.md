---
id: COR-637
core: "upstream fix suggestion"
state: "Idea. A future feature. Revisit when a live provider meets a gap of its tool that it cannot compensate"
---

# COR-637 upstream fix suggestion

An agent would suggest a fix that is ready to file, in two cases:

- A provider meets a gap of its tool that it cannot compensate. The fix is an issue or a patch for the project of the tool
- A provider has a bug of its own. The fix is an issue or a patch for Nicely

The agent would show the fix to the end user, and file nothing by itself.
Filing publishes outside the machine, so it always needs an explicit yes of the end user.

[gaps.md](../../providers/skill/nicely-provider/gaps.md) lists the gaps of a tool and what a provider does about each one.
Today, a gap without a compensation only blocks its row of the progress record.
