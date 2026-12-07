---
id: COR-639
core: "flag suggestion"
state: "Idea from an audit on dca6b5c2. Revisit when a recorded agent session shows a call lost to a mistyped flag"
---

# COR-639 flag suggestion

An unknown flag that is close to a flag of its command would get a suggestion, such as `Did you mean "--json"?`.
The hint and `next` would still open the help of that command.
A suggestion never runs the corrected call, so a flag such as `--force` stays the choice of the caller.

Today, [Usage](../north-star/contract/usage.md) suggests a close command, and never a close flag.
On `dca6b5c2`, `ncly desribe` answers `Unknown command "desribe". Did you mean "describe"?`.
`ncly describe --jsno` answers `Unknown flag --jsno.` with exit 2, and `ncly doctor --liv` answers the same way.
`flagProblem` in `sdk/command/command.go` builds that message.

The rule of close commands could apply to the local and global flags of the command.
The gain for an agent is not measured: the hint already opens the help that lists each flag.
