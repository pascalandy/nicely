---
status: accepted
---

# D088 Let trash-cli move a user file to the trash itself

## Context

Moving a file to the trash is the job of trash-cli, not a side effect of another job.
The rule protects a user from a command that deletes a file for good. This command does the opposite: the file stays in the trash, with a record of its place.
A user who names trash-cli expects the folders of trash-cli, so a second trash in the SDK would not replace it.

## Decision

Decided 2026-12-25 by Pascal, in these words: « trash-cli ; oui, livrer avec une exception écrite à la règle de la corbeille (85 %) ».
[Principle 4](../3-principles.md#4-safe-by-default) sends the first deleted user file to the OS trash through the SDK.
`ncly trashcli put` is an exception to that sentence. It calls `trash-put` of trash-cli, because the SDK has no trash yet.

- The exception covers the provider `trashcli` and its command `put` only
- Every other rule of [principle 4](../3-principles.md#4-safe-by-default) still holds for it: `--dry-run`, and `--force` or a yes in the terminal
- [COR-629](../../reference/ideas.md#core-ideas) stays open. `trashcli put` does not meet its condition, so the next command that deletes a user file still needs the OS trash in the SDK
- No other provider may call `trash-put`, or `ncly trashcli`, to pass this rule

**Rejected.** Waiting for the trash of the SDK. It has no date, and until then Nicely offers no way to remove a file that the user can undo.
A general exception for each tool that has a trash of its own. No other provider needs it yet.

## Consequences

**Limits.** On macOS, trash-cli uses `~/.local/share/Trash`, which Finder does not show. The skill of the provider says so.
The provider refuses the moves that lost files in its review, such as a mount point and a folder that holds one.
