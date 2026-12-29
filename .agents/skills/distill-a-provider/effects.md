# Effects of a command

This file holds rules of step 5 of the `distill-a-provider` skill. They apply to a command that creates, deletes, overwrites, bills, or starts a job that the tool finishes later. [Retry safety](../../../docs/reference/contract/retry-safety.md) and [Record format](../../../docs/reference/contract/record-format.md) hold the contract.

## A create

A lost answer must never create an entity twice. Follow these steps for a tool with the `create-repeats` gap of [Gaps](gaps.md). A file that a command writes needs no record, as [Operations](../../../docs/reference/contract/operations.md) says.

1. Give the command `modes.recorded`, so it takes `--run-id`
2. When the tool accepts an idempotency key, or a name that the caller chooses, derive it from the run ID. Declare the step `repeatable`
3. Otherwise, declare the step `non_repeatable`
4. Declare the step `paid` instead, whenever the request may bill

## A new local file

The Output and Dry run rows of [Generic cases](../../../docs/reference/contract/generic-cases.md) hold the contract. [Publication declaration](../../../docs/reference/contract/publication.md) defines the operations below.
For one nonempty local file in Go, use [platform.FileOutput](../../../sdk/platform/output.go) in the client.
The example below creates a new file. Supply the provider's own plan, refusal and success responses.

1. Check the input before either mode with `platform.CheckRegularInput`. Keep the original path through symlinks and `..`. Avoid `filepath.Clean`, `Join`, and `Abs` on user paths.
2. Pass a leading dash safely with the tool's option terminator or `platform.FileArg`. Reject unsupported stream operands.
3. Protect inputs and aliases with `platform.CheckDistinctPaths` (`platform.ErrSamePath`). Set `Replace` only after authorization.
4. Call `Check` in both modes. Map an occupied path separately from invalid input. For a dry run, list unverified operations in `pending_checks`. Use `provider.PendingWriteWith` when decompression or decoding checks run only during execution, and declare a complete `dry_run_schema`.
5. In execution, give the tool only the private output path. Wait for it to finish. Verify the complete result against the request.

```go
out := platform.FileOutput{Path: destination}
if err := out.Check(); err != nil {
    return refusal(err)
}
if dryRun {
    return plan(destination, "publication.link")
}
size, err := out.Publish(produce, verify)
if err != nil {
    return refusal(err)
}
return saved(destination, size)
```

Supply `produce(path string) error` and `verify(r io.Reader) error` for the format.
For a PDF, call `pdf.Verify` of `sdk/pdf` in `verify`, and never write a second check of the same shape.
Its comment lists the shapes that it refuses, such as encryption and linearization. Prove it on real files of your tool first.
Consume every byte. Decode the whole file and check any trailing bytes against the format. Compare the promised values with the source, including lengths and counts.
Reject a truncated payload even when the header matches and the tool exits zero.
Handle `errors.Is(err, fs.ErrExist)` after publication attempts just as in the initial check.
Distinguish invalid destinations from existing files. On `platform.ErrOutputChanged`, report a conflict without asking for permission again.
Never remove the destination after failure.

The SDK stages a separate copy under the process umask and publishes by link for creation or rename for replacement.
For other implementations, follow the same [publication rules](../../../docs/reference/contract/publication.md#one-local-file).

## A delete or an overwrite

A command that deletes or overwrites needs `--force` or a typed yes in a terminal, as principle 4 says. This holds on the machine and in the tool.

## A bill or partial work

A command that bills or can leave reusable partial work sets `modes.recorded`, and records a run before its first such effect, as [Operations](../../../docs/reference/contract/operations.md) says. Declare a step `paid` whenever its request may bill.
When a command may bill and a free alternative serves the same task, the skill of its provider names it.
A free alternative is a distilled tool whose access is `open` or `account`.
Then an agent can offer it after `CREDIT_EXHAUSTED`.

## A recorded command

Each recorded command gets a boundary scenario, as [the scenario rules](../../../testdata/script/README.md) say. The scenario kills the command at each step boundary through `record.Boundary` of `sdk/record/record.go`.

## A job that the tool finishes later

Split it into two commands:

- `submit` is recorded. Its record keeps the job ID of the tool before the command answers. So a lost answer never submits twice
- `status` only reads, and reports the state of the job. The caller repeats it, and no command waits past the bounds of the skill
