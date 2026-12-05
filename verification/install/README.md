# Install model

`Install.tla` models `just install` of one extension, as [Extension repository](../../docs/north-star/contract/extension-repository.md) defines it.
It asks one question: does a failed install keep the previous install usable?

`just verify-models` checks two configurations, as [verification/tlc.json](../tlc.json) lists them:

- `Current` must explore every state with no violation
- `PreFix` is the code at a11788bc, before the fix, and it must violate `KeepsUsable`

## The trace

`PreFix` fails in three states.
An extension is installed.
The install moves its old catalogs into the stage, and the next rename fails.
`install` returns the error, and its deferred `RemoveAll` deletes the stage with the old catalogs.
The previous executable and manifest stay without their `en` catalog.
Discovery then reports the extension `EXTENSION_INVALID`, as [Discovery](../../docs/north-star/contract/discovery.md) defines.

## Code mapping

| Model | Code of `sdk/extensionrepo/install.go` |
|---|---|
| `Aside` | The copy of `.toml`, and the loop that moves `.locales` and `.skill`, to `previous-*` in the stage |
| `StartPublish`, `Publish` | The loop that renames `.toml`, `.locales`, `.skill`, then the executable |
| `Fail` | A rename that returns an error, then the deferred return of each `previous-*`, then the deferred `os.RemoveAll(stage)` |
| `Crash` | SIGKILL, which skips the deferred removal |
| `first` | A first install, with no file of the slug before |
| `Fix` | FALSE is the code at a11788bc. TRUE is the current code. The stage also keeps a copy of the old manifest, and a failure puts each kept file back before the removal |

## Bounds and limits

The model has one installer and one slug.

- `KeepsExe`: a failure keeps the previous executable, or leaves none on a first install
- `KeepsUsable`: a failure keeps every file of the previous install
- `OkIsNew`: a finished install holds the new build only
- `TypeOK`: the domains of the variables

`KeepsUsable` reads "keeps the previous executable" as the previous install still working.
It leaves out two installs at once, uninstall, `scripts/install.sh`, and what a reader sees during the renames.
The record binds the model, not the Go code, so a change of the install needs a review of this mapping.
