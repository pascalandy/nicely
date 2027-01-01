# Flag groups

A flag group bounds how many member flags a call may supply. Core validates the group before execution.

In a format 2 command, the first group below counts names and the second counts enabled switches.

```toml
[[commands.flag_groups]]
flags = ["csv", "tsv", "nl"]
max = 1

[[commands.flag_groups]]
flags = ["ignore", "replace"]
max = 1
true_only = true
```

`min` defaults to `0`. `max` defaults to the number of members. Each member counts once, even when repeated. The last supplied value does not change that ordinary count. `--flag=false` still counts as supplied.

Set `true_only = true` when every member is a switch and the bounds should count only members whose last supplied value is `true`. Explicit `false` values remain in the provider call. A repeated switch contributes according to its final value.

In either format, omitting `true_only` or setting it to `false` keeps the ordinary count. `ncly describe` includes `true_only` only when it is `true`.

## Adopt enabled switch counting

Keep existing manifests in format 1 unless a group needs this rule.
First update the host and the provider SDK to versions that read format 2.
Set `format_version = 2` at the top of the manifest and keep `contract_version = 1`.
Enable `true_only` on the relevant groups, then rebuild the provider and install it with its matching manifest.

Older hosts reject format 2 before starting the provider.
They would ignore the new field in format 1 and count disabled switches.
Current hosts reject `true_only = true` in format 1 with `EXTENSION_INVALID` (exit 78).

A group with `true_only = true` rejects value-taking flags. Every group still needs at least two own flags, unique names, and bounds within its size.
