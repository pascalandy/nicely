# Initialize from a request

How can a clear request start a new attempt without a human supplying file hashes?

The human chooses the result in `Tool` and `Jobs`. The coordinator keeps both original strings before the author starts.
Neither the author nor the implementation reviewer acts as the coordinator.
An ambiguous request still needs clarification. Never infer a permission from a result.

## Independent match

1. The author prepares [the records](distillation-records.md#inventory) and saved sources outside the provider.
   Prepare the inventory and proposed selection even without an approved digest. Leave progress until initialization.
   Hand off the input directory, attempt ID, public tool name and proposed workspace. Keep the selection out of the handoff message.
2. Before reading the proposal, the coordinator takes a private snapshot of the input and checks the inventory against its sources.
   Match each original result to eligible command IDs using the operations, flags and examples. Check exclusions and dependencies.
   Use only the request and source evidence. Never use a grading key or implementation to resolve scope.
   If a result is missing, ambiguous or broader than requested, stop with the dossier and the unresolved question.
3. Record the match outside the checkout and input, inaccessible to the author. Run the trusted checkout's initializer on the snapshot.
   Use the SHA-256 of the exact inventory bytes examined. Do not copy the proposed IDs or use a digest from the author.

Example coordinator file for a single command. Replace the example inventory hash.

```toml
attempt = "convert-first"
tool = "ImageMagick (magick)"
jobs = "Convert a JPEG image to WebP"
inventory_sha256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
commands = ["jpeg-to-webp"]
```

```sh
just distill init imagemagick --mode new --attempt convert-first \
  --workspace "$parent/convert-first" --input "$snapshot" --request "$decision"
```

Use absolute paths. Keep the original tool name, including any parenthesized executable.
For `all`, set `commands = []`. The initializer requires every eligible job.
Otherwise list the distinct command IDs only. Initialization adds the required transitive internal jobs to the expected set.
The proposed selection must contain exactly that set in wave 1, with the original request verbatim.
No replacement, extra wave or inferred human exclusion is allowed. Keep explicit exclusions on the independently pinned path.

## Outcome and trust

The coordinator owns the invocation, decision and retained output. File placement alone cannot authenticate the caller.
The coordinator checks meaning. The initializer checks identity, exact request, inventory, sources, dependencies and set equality before creating anything.
It returns the frozen `selection_sha256` in the attempt record. Retain that value with the decision independently of the workspace.
On success, return the workspace and record to the same author. Check the retained digest again before review and completion.
On disagreement, report the mismatch and preserve the proposal. Never adjust the match to make it pass.
Without a trusted coordinator or an existing independent pin, stop with the complete proposal. Never approve your own selection.

Use exactly one of `--request` and `--selection-sha256` for new attempts.
Keep [the pinned path](distillation-attempts.md#start-or-restart-an-attempt) for extensions and refreshes. Restart uses only saved scope.
[Grants](distillation-attempts.md#independent-grants) remain separate. A match authorizes no delivery or external access.
