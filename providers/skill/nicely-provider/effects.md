# Effects of a command

This file holds rules of step 5 of the `nicely-provider` skill. They apply to a command that creates, deletes, overwrites, bills, or starts a job that the tool finishes later. [Retry safety](../../../docs/north-star/contract/retry-safety.md) and [Record format](../../../docs/north-star/contract/record-format.md) hold the contract.

## A create

A lost answer must never create an entity twice. Follow these steps for a tool with the `create-repeats` gap of [Gaps](gaps.md). A file that a command writes needs no record, as [Operations](../../../docs/north-star/contract/operations.md) says.

1. Give the command `modes.recorded`, so it takes `--run-id`
2. When the tool accepts an idempotency key, or a name that the caller chooses, derive it from the run ID. Declare the step `repeatable`
3. Otherwise, declare the step `non_repeatable`
4. Declare the step `paid` instead, whenever the request may bill

## A new local file

The Output and Dry run rows of [Generic cases](../../../docs/north-star/contract/generic-cases.md) hold the contract. [Publication declaration](../../../docs/north-star/contract/publication.md) defines the operations below.
Write the content in a temporary file beside the destination.
Create it with an exclusive create, under a name that no other process can predict, such as `O_EXCL` inside a new folder from `os.MkdirTemp`.
Give the file no more permission than the process umask allows. A replacement may keep the mode of the file that it replaces.
Then publish it, and remove what remains of the temporary file and folder.
Without `--force`, use `link` or `rename-noreplace`, which fail when the destination exists. With `--force`, `rename` may replace it.
Never write the destination in place, and never remove a destination by name after a failure.
Without `--force`, keep a destination that appears during the run, and refuse as for a destination that existed before it.
When the file system cannot publish this way, fail, and leave the destination as it was.
A dry run checks that the file system of the destination allows the operation, or lists it as pending, such as `publication.link`.

## A delete or an overwrite

A command that deletes or overwrites needs `--force` or a typed yes in a terminal, as principle 4 says. This holds on the machine and in the tool.

## A bill or partial work

A command that bills or can leave reusable partial work sets `modes.recorded`, and records a run before its first such effect, as [Operations](../../../docs/north-star/contract/operations.md) says. Declare a step `paid` whenever its request may bill.
When a command may bill and a free alternative serves the same task, the skill of its provider names it.
A free alternative is a distilled tool whose access is `open` or `account`.
Then an agent can offer it after `CREDIT_EXHAUSTED`.

## A recorded command

Each recorded command gets a boundary scenario, as [the scenario rules](../../../testdata/script/README.md) say. The scenario kills the command at each step boundary through `record.Boundary` of `sdk/record/record.go`.

## A job that the tool finishes later

Split it into two commands:

- `submit` is recorded. Its record keeps the job ID of the tool before the command answers. So a lost answer never submits twice
- `status` only reads, and reports the state of the job. The caller repeats it, and no command waits past the bounds of the skill
