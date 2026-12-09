# Count claims model

`Claims.tla` models how the docs check of `tools/cmd/plan` reads a count claim, such as "has twelve recipes:", and the list below it.
It asks one question: does the check report each count that its list contradicts, and only such a count?

`Moves` is the table `countMoves` of [counts.go](../../tools/cmd/plan/counts.go), row for row.
`TestCountMovesAreTheModel` fails when the two differ, so a change of the table needs a change of the model, and `just verify-models` again.

`just verify-models` checks two configurations, as [verification/tlc.json](../tlc.json) lists them:

- `ClaimsCurrent` must explore every file of at most six lines with no violation
- `ClaimsPreFix` is the docs check at the parent of 0cbe36f8, which read no count, and it must violate `NoMissedCount`

At the parent of 301ac4b4, the provider repository contract counted eleven recipes above a list of twelve, and no check refused it.
TLC finds a shorter case in four states: the start, a line that counts two items, one item, and the end of the file.

## Code mapping

| Model | Code of `tools/cmd/plan` |
|---|---|
| `Moves`, `Read` | `countMoves`, `nextCount`, and `counter.read` of `counts.go` |
| `at`, `line`, `want`, `got` | The fields of `counter` |
| `Lines`, the kinds | `kindOf` of `counts.go`: an item, an indented line, a blank line, an intro line with its count, or another line |
| `WriteItem` to `WriteOther` | `claims.check` of `claims.go` reads the next line of the file |
| `EndFile` | `claims.check` reads `endOfText` after the last line |
| `reported` | The problems that `counter.read` returns |
| `Stale`, `Items`, `Holds` | `staleCounts` of `counts_test.go` |

## Rules

- `NoMissedCount`: once the file ends, the check reports each stale count
- `NoFalseCount`: the check reports only a stale count
- `TypeOK`: the domains of the variables

A count is stale when its list holds items, but not as many as it counts.
`Stale` reads the whole file at once. After its count, a list holds each item and each indented line. It holds a blank line only when the next line that is not blank is an item.
The counter reads one line at a time, so the rules prove that its table agrees with that definition.

`TestCounterTakesEachMove` of [counts_test.go](../../tools/cmd/plan/counts_test.go) runs the real check on each file of at most five lines, and compares it with `staleCounts`.

## Bounds and limits

The model has files of at most six lines, and counts of two and three.
It leaves out how `kindOf` reads a line: code spans, fenced blocks, tables, count words, and bounds such as "at most". `TestCheckClaims` and `TestKindOfReadsEachSample` prove them.
It leaves out the claims that wait for done work.
