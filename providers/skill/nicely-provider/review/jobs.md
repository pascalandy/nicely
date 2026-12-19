# Coverage

This file holds section 0 of the [provider review](../review.md). Its checks read `$P/progress.toml`, which `providers/skill/nicely-provider/progress.md` defines.

Versioned records follow [Distillation records](../../../../docs/north-star/contract/distillation-records.md).
The repository's `tools/cmd/distill/records` package validates their TOML types, status fields, wave identities, and gap names offline.
Its diagnostics identify the file, field, and job when available. Valid incomplete rows remain readable.
The manual queries below apply to legacy records only. They do not establish approval of a versioned selection.

For versioned records, run these checks:

- **The records pass their commands.** Run `just distill check <tool>` and `just distill status <tool> --workspace <dir>`. The status command only reads the workspace
- **The records match the workspace.** Expect the candidate inventory, selection and saved sources to match the workspace byte for byte. When the coordinator recorded an [independent match](../../../../docs/north-star/contract/distillation-request.md#independent-match) of those bytes, that match already compared their meaning. Otherwise, compare the inventory with saved sources and the selection with the human decision
- **Each selected ID has a receipt.** Check every selected ID against current receipts, including earlier waves and internal jobs

Stop here for versioned records. The sections below apply to legacy records only. Skip them, and leave them out of the unfinished list.

## Legacy records

The checks need `yq`, which reads TOML. `yq --version` must name `mikefarah/yq`, and a package manager installs it, such as `brew install yq`. Start with:

```sh
T=$(mktemp -d)
yq -p toml -o json $P/progress.toml > $T/progress.json
```

A command that prints a line found a hit. A `jq` or `yq` command that fails is a hit too.

## The record

- **The record is typed.** Expect no output from each command:

  ```sh
  jq -r '(keys - ["jobs","skill","waves"])[], (.waves[]? | (keys - ["chosen","id"])[]), (.jobs[] | "\(.id): " + ((keys - ["class","command","evidence","flags","gap","id","last_failure","owner","quote","reason","source","status","tool_version","use","wave"])[]))' $T/progress.json
  jq -r '.jobs[] | select((.id | type) != "string" or (.source | type) != "string" or (.status | IN("missing","implemented","tested","blocked","out-of-scope") | not) or (.status != "out-of-scope" and (.class | IN("command","internal") | not))) | .id' $T/progress.json
  jq -r '.jobs[] | "\(.id)", "\(.source) \(.flags | tojson)"' $T/progress.json | sort | uniq -d
  ```

- **Each row holds what its status asks.** Run `jq -r '.jobs[] | select((.status == "tested" and ((.evidence // "") == "" or (.tool_version // "") == "" or has("last_failure"))) or (.status == "blocked" and (.last_failure // "") == "") or ((.status | IN("implemented","tested","blocked")) and ((.owner // "") == "" or (has("wave") | not))) or (.status == "out-of-scope" and (.reason | IN("deprecated","duplicate","interactive","tool-upkeep","excluded-by-human") | not)) or (.reason == "excluded-by-human" and (.quote // "") == "") or (.class == "command" and (.status | IN("implemented","tested")) and (.command // "") == "") or (.class == "internal" and (.use // "") == "") or (has("gap") and (if .gap == "prompt" then (.status != "out-of-scope" or .reason != "interactive") else (.status != "blocked" or (.gap | IN("no-machine-output","exit-lies","create-repeats","no-finish-check","late-job","self-update","rate-limit","out-of-credit","partial-batch") | not)) end))) | .id' $T/progress.json`. Expect no output. Then read each `blocked` row. Expect the exact error, or the missing access or sandbox, in `last_failure`
- **The record follows the current skill.** Compare `jq -r .skill $T/progress.json` with `git log -1 --format=%H -- providers/skill/nicely-provider`. Expect the same SHA. For a newer skill, the author reads it again and adds the rows that it asks for

## Each job has one row

Write the jobs of the source that `$P/intake.toml` names in `$T/source.txt`, one per line. Build the file yourself, never from the record:

- For OpenAPI documents, in JSON or in YAML, run `yq -o json <document> > $T/doc.json && jq -r '.paths | to_entries[] | .key as $p | .value | keys[] | select(test("^(get|put|post|delete|options|head|patch|trace)$")) | "\(ascii_upcase) \($p)"' $T/doc.json` on each document. Several hosts can give different results for one method and path. Then write the host of each such line, such as `GET https://b.example.com/items`. The host is the first URL of the `servers` of its operation, of its path, or of its document
- For a GraphQL schema, run `jq -r '.data.__schema as $s | ("Query","Mutation") as $k | ($s[($k | ascii_downcase) + "Type"] // empty).name as $n | $s.types[] | select(.name == $n) | .fields[] | "\($k).\(.name)"' <schema.json>` on the answer of its introspection query. Then remove the route that carries GraphQL, such as `POST /graphql`
- For a CLI, walk its `--help` tree and write each command path, such as `remote add`. Write the name of an executable without a subcommand, such as `ffmpeg`
- For an operation that only a page of the docs shows, write its method and its path from that page. Add its host when several hosts share the path

Then run:

```sh
sort -u -o $T/source.txt $T/source.txt
jq -r '.jobs[].source' $T/progress.json | sort -u > $T/rows.txt
comm -23 $T/source.txt $T/rows.txt
comm -13 $T/source.txt $T/rows.txt
```

- **No job lacks a row.** Expect no output from `comm -23`. An `out-of-scope` job keeps its row
- **No row is stale.** Expect no output from `comm -13`. One row for `POST /graphql` is such a hit. In a refresh, accept a row that the pull request reports as removed by the new version
- **No source hides a GraphQL API.** Run `rg -n -i 'graphql|gql' $P/intake.toml`, and the same search on the OpenAPI document. Expect a GraphQL schema among the sources for each hit that names a GraphQL endpoint

## No executable stands for its jobs

For each flag-driven path, write each flag that its help lists in `$T/flags.txt`, as `<path> <flag>`. Then run these commands, with each flag-driven path as `<path>`:

```sh
jq -r --arg p '<path>' '.jobs[] | select(.source == $p and (has("flags") | not)) | .id' $T/progress.json
jq -r '[.jobs[] | select(has("flags"))] | group_by(.source)[] | select(length < 2) | .[0].source' $T/progress.json
sort -u -o $T/flags.txt $T/flags.txt
jq -r '.jobs[] | select(has("flags")) | .source as $s | .flags[] | "\($s) \(.)"' $T/progress.json | sort -u > $T/named.txt
comm -23 $T/flags.txt $T/named.txt
```

- **A flag-driven path has a row per job.** Expect no output from the two first commands
- **Each flag has a row.** Expect no output from `comm -23`
- **Each row is one call.** For each `tested` row with `flags`, read the call of its `evidence`. Expect each flag of the row in that one call
- **No call of the manual lacks a row.** Read the examples of the manual page and of the help of each leaf. Expect a row with the same flags for each call of a flag-driven path that they show

## The wave

- **The human chose each wave.** Run `jq -r '. as $r | (if (.waves | type) != "array" or (.waves | length) == 0 then "no wave" else empty end), (.waves[]? | .id as $i | select((.chosen // "") == "" or ([$r.jobs[] | select(.wave == $i)] | length) == 0) | "wave \($i): no words of the human, or no job"), ((.waves | map(.id)) as $w | .jobs[] | select(has("wave")) | select(.wave as $i | $w | index($i) | not) | "\(.id): no wave \(.wave)")' $T/progress.json`. Expect only `no wave` before the human chooses the first wave. After that, expect no output
- **The count of verified jobs is stated.** Run `jq -r '.jobs | map(select(has("wave"))) | "\(map(select(.status == "tested")) | length) of \(length) jobs of the waves are verified"' $T/progress.json`. Expect the same count in the report of the author, also when it is 0
- **A claim of done has a verified wave.** For a claim of done for the wave `<n>`, run `jq -r --argjson w <n> '(if (.waves | map(.id) | index($w)) == null then "no wave \($w)" else empty end), (.jobs[] | select(has("wave") and .wave <= $w and .status != "tested") | "\(.id): \(.status)")' $T/progress.json`. Expect no output
- **A refresh adds no job to a wave.** In a refresh, run `git diff origin/main...HEAD -- $P/progress.toml | rg '^\+wave'`. Expect no output, unless a new `[[waves]]` table quotes the human

## The commands

- **The record matches the commands.** Run `ncly describe <tool> --json`. Expect the `command` of each `implemented` or `tested` row to name a path of the answer. Expect each executable command path that exposes a job to be the `command` of a row. List the other paths apart, each with its reason, such as the provider root, a group, or a support command of the provider alone
