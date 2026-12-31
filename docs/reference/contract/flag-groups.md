# Flag groups

A flag group bounds how many member flags a call may supply. Core validates the group before execution.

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

The field is optional and defaults to `false`, so manifests written before it existed keep their behavior. `ncly describe` includes `true_only` only when it is `true`.

A group with `true_only = true` rejects value-taking flags. Every group still needs at least two own flags, unique names, and bounds within its size.
