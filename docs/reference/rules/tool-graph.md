# Tool graph

This part of the [core rule index](README.md) holds the rules of the [tool graph][readme], which [D079][d079] decides.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| T01 | The graph file parses, and holds no unknown key and no collection or tool twice | [Tool graph][readme] | [Graph check][graph], [graph test][graph-test] |
| T02 | A collection holds its required keys, and no two collections name one issue | [Tool graph][readme] | [Graph check][graph], [graph test][graph-test] |
| T03 | A tool has a kind of `cli`, `api`, or `os`, its evidence, and a status of `candidate` or `distilled`. Its access, when it has one, is `open`, `account`, or `paid`. Only a `cli` can have an `executable`, one name that differs from the name of the tool | [Tool graph][readme] | [Graph check][graph], [graph test][graph-test] |
| T04 | A tool names at least one collection, and each entry of `collections` names a collection of the graph | [D079][d079] | [Graph check][graph], [graph test][graph-test] |
| T05 | A distilled tool names its provider, and a candidate names none | [D079][d079] | [Graph check][graph], [graph test][graph-test] |
| T06 | An install is for `macos` or `linux` and holds a command. Its `with` names a tool, and no chain of `with` loops | [D079][d079] | [Graph check][graph], [graph test][graph-test] |
| T07 | A distilled tool needs a local provider manifest unless `external = true`. Only distilled tools can set `external = true` | [Tool graph][readme] | [Graph check][graph], [graph test][graph-test] |
| T08 | An install or an access enters the graph only after a check, never from memory | [Tool graph][readme] | Prose on purpose: only the author knows where an install or an access comes from |
| T09 | The graph file is exempt from the size limit, and no other file of its folder is | [D079][d079] | [Limits][limits], [limits test][limits-test] |
| T10 | Epic #520 and each collection issue show what the graph holds | [Tool graph][readme] | Prose on purpose: Pascal decides when the issues change, and `just tool-issues` names each issue that differs |
| T11 | A provider with distillation records and a manifest has a distilled entry that names it. Each provider has one row of tasks on a linked page of the `use-nicely` catalog | [Distillation records][records] | [Record check][record-check], [record test][record-test], [catalog test](../../../tools/cmd/distill/finish/catalog_test.go), partial: task wording |

[readme]: ../../tool-graph/README.md
[records]: ../contract/distillation-records.md#offline-validation
[record-check]: ../../../tools/cmd/distill/check.go
[record-test]: ../../../tools/cmd/distill/check_test.go
[d079]: ../../explanation/decisions/D079-tool-graph.md
[graph]: ../../../tools/cmd/toolgraph/graph.go
[graph-test]: ../../../tools/cmd/toolgraph/graph_test.go
[limits]: ../../../tools/cmd/plan/limits.go
[limits-test]: ../../../tools/cmd/plan/limits_test.go
