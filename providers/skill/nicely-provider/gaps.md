# Gaps of a tool

This file lists the gaps that a tool can have in the handling of its own state, for step 2 of the `nicely-provider` skill. A provider absorbs a gap, and never hides it. The name of each gap is also a value of `gap` in the progress record.

| Gap | The tool | The provider | The test that proves it | Relies on |
|---|---|---|---|---|
| `no-machine-output` | Prints only text for humans | Parses the text in the client into a typed value. Answers `RUNTIME` when the shape drifts. Sets `LC_ALL=C` when the text depends on the locale | A drifted output gives `RUNTIME` with exit 1 | [Wrapped programs](../../../docs/north-star/contract/wrap.md) |
| `exit-lies` | Exits 0 on a failure, or with one code for several causes | Reads the result through the client after the effect, and answers from that read | A failure path asserts its code while the tool exits 0 | [Operations](../../../docs/north-star/contract/operations.md) |
| `create-repeats` | Creates a second entity when a call repeats | Follows [A create](effects.md#a-create) | The repeat of a create with the same run ID | [Retry safety](../../../docs/north-star/contract/retry-safety.md) |
| `no-finish-check` | Cannot say after a crash whether the work finished | Leaves the step `unknown`. A repeat answers `RESUME_UNSAFE` | The boundary scenario, killed after the intent | [Inspection and explicit resume](../../../docs/north-star/contract/inspection-and-explicit-resume.md) |
| `late-job` | Answers at once, and finishes the work later | Follows [A job that the tool finishes later](effects.md#a-job-that-the-tool-finishes-later) | A lost answer of `submit`, then `status` | [Record format](../../../docs/north-star/contract/record-format.md) |
| `prompt` | Opens a prompt | Passes the flag that turns the prompt off. Without such a flag, the row is `out-of-scope` with `interactive` | A live test with an empty stdin ends within its bound | [Wrapped programs](../../../docs/north-star/contract/wrap.md) |
| `self-update` | Updates itself during a run | Turns the update off for the call, when the tool allows it | The version of the tool is the same before and after a run | [Record format](../../../docs/north-star/contract/record-format.md) |
| `rate-limit` | Refuses calls for a while | Answers `TEMPORARY` with exit 75 only when Retry safety holds, and `RUNTIME` otherwise | A refused call asserts its code and its exit. On a service without a sandbox, a fake server gives the refusal that the intake cites | [Retry safety](../../../docs/north-star/contract/retry-safety.md) |
| `out-of-credit` | Refuses a call because the account has not enough credit for it | Gives `CREDIT_EXHAUSTED`, whose exit is 78, as the code of the call or of its item, as [Output](../../../docs/north-star/contract/output.md) ranks them. Its hint says where to add credit, and it has no `next` | A refused call asserts its code and its exit | [Error codes](../../../docs/north-star/contract/error-codes.md) |
| `partial-batch` | Applies part of a batch, then fails | Gives one entry of `results` per item, each with its own `ok`, from a read after the batch | A batch with one bad item asserts each `ok` and exit 1 | [Output](../../../docs/north-star/contract/output.md) |

## Two rules

1. **A gap without a compensation blocks the row.** Mark the row `blocked`, with the name of the gap in `gap` and the exact error in `last_failure`. Never report it as a success. The one exception is `prompt`, whose row is `out-of-scope` with `interactive`, as the table says
2. **A gap that needs a missing capability of Nicely goes to the backlog.** Examples are batch continuation, which [COR-621](../../../docs/backlog/COR-621-resume-sdk.md) holds, and a field for the wait that a rate limit asks. File a 6xx item, or comment on the item that exists. Never write a workaround in the provider
