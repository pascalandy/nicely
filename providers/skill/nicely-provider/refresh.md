# Refresh a provider

This file holds the refresh path of the `nicely-provider` skill. The input is one provider and one new version of its tool. One refresh is one pull request for one provider. It uses the network, so it runs only on request.

After `P=providers/<tool>` and `T=$(mktemp -d)`, from the root of the checkout:

1. **Tested version.** Run `yq -p toml -o json $P/progress.toml | jq -r '[.jobs[] | select(.status == "tested") | .tool_version] | unique[]'`. The `tool_version` of each `tested` row is what the refresh compares against.
   Done when your report lists the tested version of each verified job.
2. **Source diff.** Build `source.txt` from the source of the tested version, then from the source of the new one, with the commands of `providers/skill/nicely-provider/review/jobs.md`. `comm` then lists each new job and each removed one. For a flag-driven path, compare the flags and the example calls the same way. Then compare what each verified job uses: the help of its path, or the object of its operation or field.
   Done when you hold the new jobs, the removed jobs, and each change under a verified job.
3. **New rows.** Give each new job a row with the status `missing` and no `wave`. Never add one to a wave: the human chooses each wave.
   Done when the coverage checks list no omission for the new source.
4. **Live tests.** Run the live tests of each `tested` row against the new version on the test target, as step 6 of the skill says.
   Done when each verified job passed or failed, or the exact error that stopped the run is known.
5. **Verdict.** State one verdict in the pull request, with the tested version, the new one, and the new rows.
   Done when the pull request holds the verdict and the changes of its row.

| Verdict | When | What the pull request changes |
|---|---|---|
| `widen` | Each verified job passes, and nothing that it uses changed | The `tool_version` of each `tested` row becomes the new version |
| `update` | A verified job fails or changes its behavior, or the new source lacks a job | The provider, from the first step of the skill that is no longer done. A failed row returns to `implemented` with its `last_failure` |
| `blocked` | The refresh cannot run | Nothing but the report of the exact error, or of the missing access |

A job that the new source lacks keeps its row until the human decides. Report it with the `update` verdict.
