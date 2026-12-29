# Manifest

The TOML manifest declares the provider's commands, errors, and warnings. Commands follow [Command descriptions](command-descriptions.md). Text fields hold catalog IDs.

```toml
format_version = 1
contract_version = 1
domain = "hello"

[[commands]]
path = "hello"
summary = "hello.summary"

[[commands]]
path = "hello run"
summary = "hello.run.summary"
examples = ["ncly hello run Ada", "ncly hello run --greeting Hi Ada --json"]

[[commands.args]]
name = "name"
summary = "hello.run.name"

[[commands.flags]]
name = "greeting"
shorthand = "g"
value = "text"
summary = "hello.run.greeting"

[[commands]]
path = "hello check"
summary = "hello.check.summary"
result = { kind = "report" }

[[errors]]
code = "HELLO_GRUMPY"
exit = 1
commands = ["hello run"]
modes = ["run"]

[[warnings]]
code = "HELLO_UNNAMED"
commands = ["hello run"]
```

| Key | Type | Meaning |
|---|---|---|
| `format_version` | integer | The manifest format, `1` |
| `contract_version` | integer | The contract version that the provider speaks, `1`, as `NCLY_CONTRACT_VERSION` carries it |
| `domain` | string | The family of work, as [Provider identity](provider-identity.md) defines |
| `name` | string | Optional. The job within the domain, as [Provider identity](provider-identity.md) defines |
| `commands` | array | One declaration per command. Help lists them in alphabetical order, as it lists core's |
| `commands[].path` | string | The words after `ncly`, separated by one space, such as `hello run`. The provider declares its root and descendants under [Provider identity](provider-identity.md) |
| `commands[].summary` | string | The catalog ID of its one-line summary |
| `commands[].examples` | array | Full command lines, as strings that are never translated |
| `commands[].args` | array | The positional arguments in order, each with `name` and `summary`, a catalog ID |
| `commands[].flags` | array | The command's own flags, each with `name`, the long name without `--`, `summary`, a catalog ID, and the optional `shorthand`, one ASCII letter, and `value`, the name of the value, such as `text`. A flag without `value` is a switch |
| `commands[].args[].type`, `commands[].flags[].type` | string | Optional. The type of the value: `string`, `boolean`, `integer`, or `number`. An argument and a flag that takes a value default to `string`, and a switch is a `boolean` |
| `commands[].args[].required`, `commands[].flags[].required` | boolean | Optional. `true` when every call gives the value. Validation answers `USAGE_INVALID` before the command runs when a call lacks it |
| `commands[].args[].variadic`, `commands[].flags[].variadic` | boolean | Optional. `true` when it takes several values: the last argument takes every remaining word, and a flag takes one value each time it appears, which [Dispatch](dispatch.md) passes in the caller's order |
| `commands[].args[].values`, `commands[].flags[].values` | array | Optional. The only values that it accepts, as strings that its type reads, such as `["small", "large"]`. Validation answers `USAGE_INVALID` for any other value, and the form for missing values of [Modes](modes.md) offers them as a choice |
| `commands[].args[].minimum`, `commands[].flags[].minimum` | number | Optional inclusive lower bound for an integer or number |
| `commands[].args[].maximum`, `commands[].flags[].maximum` | number | Optional inclusive upper bound for an integer or number |
| `commands[].flags[].default` | typed value | Optional. The default of a flag that takes a value, of the flag's type, which [ncly describe](../core-spec.md#ncly-describe) reports. Core passes only the flags that the caller set, so the command applies its own default. A switch defaults to `false` |
| `commands[].flag_groups` | array | Optional. Each group has `flags`, the long names of some of the command's own flags, and the integers `min`, `0` when absent, and `max`, the number of its flags when absent: how many of them a call may set. Validation answers `USAGE_INVALID` before the command runs when a call sets fewer or more |
| `commands[].effects` | table | Optional. The booleans `user_writes`, `network`, and `paid`, each `false` when absent. A command that omits the table permits no assumption, so [ncly describe](../core-spec.md#ncly-describe) reports each effect `true` |
| `commands[].modes` | table | Optional. The booleans `dry_run`, `recorded`, and `resume`, each `false` when absent. `dry_run` gives the command `-n, --dry-run`, and `recorded` gives it `--run-id <id>`, after its own flags. A running command that sets `user_writes` to `true` also sets `dry_run` |
| `commands[].args[].values_from`, `commands[].flags[].values_from` | table | Optional. Where completion finds the values that only a provider knows, such as skill names, as [Completion values](completion-values.md) defines. `command` is the path of a list command of this provider or of another one, such as `skill list` for a skill name. `key` is the key of its answer that holds an array of objects. `field` is the string key of each object to suggest |
| `commands[].result` | table | The command's result, the same object as `result` in [ncly describe](../core-spec.md#ncly-describe). Its `kind` is `object`, the default, `batch`, `report`, or `text`, which tells core how to check the answer |
| `commands[].result.schema`, `commands[].result.dry_run_schema` | table | Optional. The JSON Schema, draft 2020-12, of the data keys of a normal answer and of a dry-run answer: an object schema, whose `required` keys a success holds. For a batch, its `results` may give the schema of an item's keys. A `$ref` points inside the same schema, such as `#/$defs/item`. [ncly describe](../core-spec.md#ncly-describe) returns the schema of the whole answer from it |
| `commands[].doctor` | boolean | Optional. `true` marks the provider's status command, which doctor runs to collect the provider's own checks, as [Status command](status-command.md) defines |
| `commands[].config` | array | Optional. The config keys that the command reads, as dotted paths under its slug, such as `agent.model` or `video-convert.preset`. A table key covers every key beneath it. [ncly describe](../core-spec.md#ncly-describe) reports their values and sources, and doctor checks the provider's table against them, as [Configuration](configuration.md) defines |
| `commands[].requires.bins` | array | The names of the programs that the command may run, each a key of `programs` |
| `commands[].requires.keys` | array | The services whose keys the command may need, each a service name, as [Keys](keys.md) defines. `ncly auth status` and `ncly doctor` read them, and core passes their granted keys, as [Grants](grants.md) defines |
| `errors` | array | The provider's own error codes, each with `code` and `exit`, in the order that decides which one leads an answer, as [Output](output.md) defines |
| `warnings` | array | The provider's own warning codes, each with `code` and no `exit` |
| `errors[].commands`, `warnings[].commands` | array | Optional. Command paths where the code can occur. Without this scope, the code applies to every command that runs |
| `errors[].modes`, `warnings[].modes` | array | Optional. Execution modes where the code can occur: `run` or `dry_run`. Without this scope, each selected command contributes every mode it offers |
| `errors[].untested`, `warnings[].untested` | string | Optional. A reason to defer scenario coverage, with an issue URL such as `https://github.com/OWNER/REPO/issues/123` |
| `programs` | table | One table per program that a command may run, keyed by the name of the executable that core looks for in `PATH`, such as `[programs.ffmpeg]`, so that each program has one definition. [Required programs](../core-spec.md#required-programs) defines how doctor checks them |
| `programs.<name>.conditional` | boolean | Optional. `true` when a command needs the program only for some configs or invocations, and no command needs it on every call. Doctor never checks a conditional program |
| `programs.<name>.version` | string | Optional. The oldest version that works, as numbers joined by dots, such as `6.0`. Without it, finding the program is enough, and doctor starts no probe |
| `programs.<name>.probe` | array | Optional. The arguments that make the program print its version, `["--version"]` by default, such as `["-version"]` for `ffmpeg` |
| `programs.<name>.install` | table | Optional. One install command per package manager, each an array of words under the name of its package manager, such as `pacman = ["sudo", "pacman", "-S", "ffmpeg"]`. [Required programs](../core-spec.md#required-programs) lists the names that doctor knows |
| `keys` | table | Optional. One table per service that needs more than its name, keyed by the service's name, such as `[keys.anthropic]`, as `programs` holds one table per program |
| `keys.<service>.optional` | boolean | Optional. `true` when each command that declares the service runs without its key, such as a harness that falls back to its own login, as [Grants](grants.md) defines |

Core reads only the keys of this table and ignores any other, as [Compatibility](compatibility.md) asks of readers. A field that an older core must not ignore needs a new `format_version`, which that core rejects instead of misreading.

A manifest must also follow the rules in [Valid manifest](valid-manifest.md).

Code scopes declare applicability. They do not restrict runtime admission.
The [test kit](test-kit.md#declared-codes) requires each declared code in its scope, or an `untested` reason.
Declared warnings appear in the registry's code list. Undeclared warnings with the provider prefix remain valid, as [Error codes](error-codes.md) defines.
