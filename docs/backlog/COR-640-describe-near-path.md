---
id: COR-640
core: "describe near path"
state: "Idea from an audit on dca6b5c2. Revisit when COR-639 is planned"
---

# COR-640 describe near path

`ncly describe` with an unknown path under a known group would send the caller to that group.
For `ncly describe transcript run youtub`, `next` would be `["ncly","describe","transcript","run"]`.
The group is the longest start of the path that names one.

Today, [ncly describe](../north-star/core-spec.md#ncly-describe) answers `NOT_FOUND`, and its `next` is `["ncly","describe"]`.
On `dca6b5c2` with four installed providers, that `next` lists 29 commands.
`ncly describe transcript run --json` lists two entries, and one is `transcript run youtube`.
`notFound` in `internal/cli/describe.go` builds the answer.

`core-spec.md` sets that `next`, and `testdata/script/describe_list.txtar` asserts it, so the change starts there.
A caller that follows `next` today gets the whole list that `ncly describe` prints.
A narrower `next` changes that documented answer, so a decision must rule on it under [Compatibility](../north-star/contract/compatibility.md).
The gain for an agent is not measured.
