# Result folder model

`Reserve.tla` models the result folder of `ncly transcript run youtube`.
[Output and cookies](../../extensions/transcript/spec/output-and-cookies.md) defines how a run reserves it.
It asks one question: can two runs write into one folder, or into a folder that a user already holds?

`just verify-models` checks one configuration, `ReserveCurrent`, as [verification/tlc.json](../tlc.json) lists it.
It is the code at a11788bc, and it must explore every state with no violation.

## Code mapping

| Model | Code of `extensions/transcript/execute.go` |
|---|---|
| `Record` | `reserve` sets `output_dir` to the candidate, then `run.Begin` persists it |
| `Mkdir` | `os.Mkdir`, then `name-2` and the next candidates on `EEXIST`, up to `maxCandidates` |
| `Write` | The ack, after which the engine writes its three files into the folder |
| `Crash` | SIGKILL at any point, which keeps the last recorded candidate |
| `Taken` | Folders of the user that hold a candidate name before any run |

## Bounds and limits

The model has three runs with distinct run IDs, four candidates, and one folder of the user.

- `NoSharedFolder`: a run writes only into the folder that its own `mkdir` created
- `RecordedFirst`: the record names a folder before the run creates it
- `TypeOK`: the domains of the variables

A run that recorded a candidate and died before its `mkdir` names a folder that a later run may create.
The spec accepts that case, so the model checks no rule against it.
It leaves out the sync of the parent, a failed `Begin`, the ack time limit of the engine, and two runs with one run ID.
The record binds the model, not the Go code, so a change of the reservation needs a review of this mapping.
