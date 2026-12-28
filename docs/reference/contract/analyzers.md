# Analyzers

This part says which Go analyzers the SDK holds, and how core and a provider repository run them.
[D068](../../explanation/decisions/D068-verification-map.md) puts these checks at level 2, with core as their owner.

## How they run

The package `sdk/analysis` holds the rules, and its command `nicelyvet` serves them to `go vet -vettool`.
`nicelyvet` only reads the packages that `go vet` gives it, so `go run` of it on a package path fails.

- Core's `just lint` runs them on every package of core, its tools, and its fixture providers, through the `tool` line of `go.mod`
- `providerrepo check`, which `just check` of a provider repository calls, runs them after `go vet`

`providerrepo check` builds `nicelyvet` into a scratch folder from the Nicely module that the repository pins.
A provider therefore gets the rules of its pinned version, with no copy of a rule and no change to its recipe.
A new rule reaches a provider after `just update` to the Nicely release that adds it.

A rule reads production files only.
It skips each `_test.go` file, because a test can do on purpose what the rule refuses.

## Rules

| Rule | Refuses | Use instead | Past mistake |
|---|---|---|---|
| `markdownreader` | Independent fence or heading scans in Nicely checks | `sdk/markdown` | The parents of 447daa0a and 2363b86b |
| `callerenv` | `os.Environ` or `syscall.Environ` in `sdk/providerrepo`, `sdk/providertest`, `sdk/verification`, and their child packages, outside the exact allowed readers below | An [owned run](owned-runs.md) | The parent of 09809608 |
| `sharedstream` | Two different writers for the `Stdout` and `Stderr` of one `exec.Cmd` or `runner.Program` that reach the same destination, unless it is an `*os.File` or `io.Discard` | One writer value for both streams | #564, at b01764a0 |
| `boundary` | Raw `os.Environ` or `syscall.Environ` assigned to a child, or the path patterns below | Filter with `runner.Environ`. Preserve link and parent components until lookup | 05fe4802a, 045c142b0, 2c1b5b428 |
| `fileidentity` | File identity combined with metadata, or size combined with modification time | `platform.Unchanged` | The parents of e4850ca0a and d442a7fd4 |
| `stagedreplace` | A provider rename that can replace a user file without a reason | `platform.FileOutput` or `platform.PublishStaged` | FFmpeg and QPDF at d97f0be6a |

**boundary.** The environment check reads direct assignments and keyed literals of `exec.Cmd`, `runner.Program` and `verification.Options`.
It checks the environment argument of `runner.CheckProgram`, which passes that environment to the version probe.
The analyzer follows built-in `append` and local values with a single initializer. Reassignments, helper calls and implicit inheritance need review.
The SDK signature test classifies exported functions and methods that take string slices or options with an `Env` string slice.
The path check flags splitting a cleaned name while inspecting the original with `os.Stat`.
It flags `os.ReadDir(filepath.Clean(dir + "."))` when `dir` comes from `filepath.Split`.
The check follows local names for the cleaned result when each has one initializer.
It permits cleaning before `Lstat`, where a trailing slash can hide the link itself.
It also rejects a slash appended to the root of `filepath.Walk` or `filepath.WalkDir`.
These walkers clean child paths even when the root ends with a slash. A link followed by `..` can then select another folder.
Use `os.ReadDir` and preserve the supplied prefix when descending.

Review other path operations, including `os.Readlink` or a walk on a cleaned root, reassigned paths and paths returned by helpers.

The offline program check reads direct calls to `runner.Lookup`, `runner.CheckProgram` and `exec.LookPath` in provider code.
It misses lookups through function variables, private wrappers with dynamic arguments, and programs resolved by another process.

**markdownreader.** Repository checks read ATX headings and fenced code with the same line reader.
Goldmark reads fence indentation within each list item or quote and ignores fence markers inside HTML comments.
The table extension keeps escaped pipes inside their cells.
Each line belongs to prose, a heading, a table, code, HTML, or frontmatter.
Checks see only visible content unless they request another kind. Scripts use the indentation that Goldmark renders.
The documentation check reads error codes in JSON envelopes from both fenced and indented code. Prose and link checks ignore both.
Every reader tests its input both visible and hidden in each kind of example.
Only a complete shell block at the document root supplies release installation commands.
A closing line holds only the same marker, at least as long, and optional spaces or tabs.
An unclosed block reaches the end of the file.
Inline code ends at the next backtick run of the same length. A shorter run inside it exposes no link.
The analyzer checks constant marker arguments of string operations in the documentation, repository, and tools checks.
For constant regular expressions, each alternative can start with anchors, indentation, and captures before a literal marker.
A heading needs a blank after the hashes. A fence needs at least three identical backticks or tildes.
The check recognizes repeated marker characters. It skips computed patterns, repeated groups, and character classes that merely allow a marker.
It reports fence prefixes and heading patterns. A single hash followed by a space can introduce a shell comment.
The rule also checks titled headings with two to six hashes in string operations, equality comparisons, and switch cases.
The constant may end with one LF or CRLF. Writing headings and comparing multiline documents remain valid.
For a marker in another format, add `// markdownreader: reason` on the line that uses it.

**callerenv.** Each check that copies the environment of its caller filters it in its own way.
Each new caller setting then needs a fix in each copy, as 17 past corrections did.
The rule reads a call and a function value.
It reads each owned package and every path starting with that package followed by `/`.
A similar prefix such as `sdk/providertestx` is outside its scope.
The allowed readers match the exact package and function; a child package never inherits an allowance.
`providerrepo.NewOwnedRun` builds owned runs.
`providerrepo.updateEnviron` removes `GIT_*` for updates, repository checks, `just contract`, and readiness Git probes.
`providertest/guard.stage` preserves the isolated scenario environment across `exec`.
`providertest/fake.run` prints environment names, never values, for its `env` action.
A provider package is outside these SDK paths.
A program that starts with no `Env` inherits the environment of the caller too, and the rule cannot see that.

**sharedstream.** `os/exec` copies each stream of a child in its own goroutine, unless both fields hold one writer value.
`sdk/runner` does the same.
Two writers that share a `bytes.Buffer` then write it at once, and the buffer can panic, as `just check` did at random in #564.
The rule tracks each child lifetime within one function, checking streams when a child runs, passes to a child call, or returns.
It resets on reassignment, separates shadowed variables, and merges branches by intersection to avoid false positives.
A destination is a variable, a field, or the operand of `&`, given directly or through `io.MultiWriter`.
`*os.File`, `io.Discard`, and `nil` are safe for concurrent use, so they may appear in both.
The rule follows no writer variable, so `w := io.MultiWriter(&b, log)` then `Stdout: w, Stderr: &b` passes.

`sdk/runner` gives `io.Discard` the null device, as it gives `nil`, so no descendant holds a pipe that nobody reads.
The rule `runnerdiscard` of COR-104-T2 refused `io.Discard` until then, and a provider at an older pin still runs it.

**fileidentity** and **stagedreplace.** See [Analyzers of file replacement](analyzers/file-replacement.md).

## Add a rule

1. Write cases that repeat the past mistake, and see them fail.
2. Add the rule as a package beside `sharedstream`.
3. List the rule in `Analyzers` of `sdk/analysis`.
4. Add a row to the table of [Rules](#rules).
