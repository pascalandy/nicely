# Analyzers of file replacement

This page describes two rules of the [analyzers](../analyzers.md). They keep a command from discarding the edit of another program.

## fileidentity

A writer can change the bytes in place and restore the size and modification time.
Use [platform.Unchanged](../publication.md#one-local-file) to include the change time in the comparison.
Outside `sdk/platform`, the rule matches the same pair of file observations within one function.
It checks `os.SameFile` with a size, mode or modification time comparison, and size with modification time.
It recognizes equality, inequality and `time.Time.Equal` in either order.
The comparison includes permission bits and modification times converted to Unix timestamps.
It captures file identities at assignment and follows local aliases of functions, but does not trace values across function calls.
An identity check alone can compare two paths and remains valid.
The rule misses `ModTime().Compare` and masked permissions.
When a comparison intentionally ignores metadata changes, explain the exception with `// fileidentity: reason` immediately before the comparison.
For example, a new hard link changes the source's change time.
The kit helper `kept` compares only identity and mode because it records the inode before writing its own bytes.

## stagedreplace

A rename can discard another writer's file even when the user agreed to replace an earlier version.
The rule checks provider references to Go and Unix rename functions, including `os.Root.Rename`.
A hard link and a rename with an explicit no-replace flag cannot replace a file.
A local constant equal to that flag also qualifies.
Neither rule detects direct `os.WriteFile` or `os.Create` calls on a user path, or removal followed by linking.
For a private move, a directory reservation or a specialized check, explain the safety condition on the line before the call.
Start that comment with `// stagedreplace:`.
Reviewers verify the reason and that the provider takes the destination snapshot before processing.
