# Install model

`Install.tla` models `just install` of one extension, as [Extension repository](../../docs/north-star/contract/extension-repository.md) defines it.
It asks two questions.
Does a failed install keep the previous install usable?
When a file of the previous install cannot go back, does the stage still keep it?

`just verify-models` checks three configurations, as [verification/tlc.json](../tlc.json) lists them:

- `Current` must explore every state with no violation
- `PreFix` is the code at a11788bc, before the restore, and it must violate `KeepsUsable`
- `RestorePreFix` is the code at 4a91f609, before a failed restore kept the stage, and it must violate `Recoverable`

## The traces

`PreFix` fails in three states.
An extension is installed.
The install moves its old catalogs into the stage, and the next rename fails.
`install` returns the error, and its deferred `RemoveAll` deletes the stage with the old catalogs.
The previous executable and manifest stay without their `en` catalog.
Discovery then reports the extension `EXTENSION_INVALID`, as [Discovery](../../docs/north-star/contract/discovery.md) defines.

`RestorePreFix` fails in four states.
The install copies the old manifest into the stage, and moves the old catalogs there.
A rename fails, and the restore cannot put the old catalogs back either, such as on a full disk.
The deferred `RemoveAll` then deletes the stage, which held the only copy of the old catalogs.

## Code mapping

| Model | Code of `sdk/extensionrepo/install.go` |
|---|---|
| `Aside` | The copy of `.toml`, or of its symlink, and the loop that moves `.locales` and `.skill`, to `previous-*` in the stage |
| `StartPublish`, `Publish` | The loop that renames `.toml`, `.locales`, `.skill`, then the executable |
| `Fail` | A rename that returns an error, then the deferred return of each `previous-*`, then the deferred `os.RemoveAll(stage)` |
| `lost` | Each `previous-*` whose return failed, such as on a full disk |
| `Crash` | SIGKILL, which skips the deferred removal |
| `first` | A first install, with no file of the slug before |
| `Fix` | FALSE is the code at a11788bc. TRUE puts each kept file back before the removal. The stage also keeps a copy of the old manifest |
| `FixRestore` | FALSE is the code at 4a91f609, which ignores a failed return. TRUE is the current code: a failed return keeps the stage, and the error names it |

## Bounds and limits

The model has one installer and one slug.

- `KeepsExe`: a failure keeps the previous executable, or leaves none on a first install
- `KeepsUsable`: a failure whose returns all succeed keeps every file of the previous install
- `Recoverable`: after a failure, each file of the previous install is in its place or in the stage
- `OkIsNew`: a finished install holds the new build only
- `TypeOK`: the domains of the variables

`KeepsUsable` reads the restore as the previous install still working.
It leaves out two installs at once, uninstall, `scripts/install.sh`, and what a reader sees during the renames.
The record binds the model, not the Go code, so a change of the install needs a review of this mapping.
