# Contract, provider, repository, and i18n

The [core rule index](README.md) lists SDK checks by owner.
See [Test kit](kit.md) for S09 to S18, [Documentation](documentation.md) for S65, and [Formal models](models.md) for S56 to S58.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| S01 | Contract declarations, codes, verdicts, and modes agree with the contract source | [codes.go][contract-codes] | [Spec test][contract-spec], [parity test][parity], [verdict test][verdict] |
| S02 | Add a consumer compatibility case for each change of a machine value or a stored format | [codes.go][contract-codes] | Prose only |
| S03 | Standalone and bundled providers share the path of the manifest, the handler, and the answer | [provider.go][provider] | [Bundled scenario][bundled], [ncly main test][ncly-main] |
| S04 | A run extracts its workers to a private temporary folder, and removes it when the handler returns | [provider.go][provider] | [Program test][program-test], [wrap scenario][wrap] |
| S05 | A handler never deletes the worker folder of the SDK | [provider.go][provider] | Prose only |
| S06 | Worker folders go before signal cleanup ends, at least a second before core sends SIGKILL | [provider.go][provider] | [Wrap stop scenario][wrap-stop], partial: the timing follows the budgets |
| S07 | Repository checks, contract lookup, update, install, and uninstall stay on the shared export program | [install.go][repo-install], [providerrepo main][repo-main] | [program.go][repo-program], [template recipes test][recipes-test], partial: copied recipe calls |
| S08 | Print test notices after the results of the Go packages, and keep the exit of a failed test | [install.go][repo-install], [test main][repo-test-main] | [test.go][repo-test], [template recipes test][recipes-test] |
| S19 | Each `en.toml` entry has a translator description. Translations omit descriptions except `"Same as English: <reason>"` | [i18n.go][i18n], [Text of a provider][provider-text] | [Rules test][i18n-rules], [rules.go][i18n-rules-go], [english.go][i18n-english] |
| S20 | Catalog IDs start with their domain | [i18n.go][i18n] | [rules.go][i18n-rules-go], [rules test][i18n-rules], partial: core prefixes |
| S21 | Never use a message ID again for another meaning | [i18n.go][i18n] | Prose only |
| S22 | Plural entries follow their language's CLDR forms and keep template field parity across forms | [i18n.go][i18n], [Text of a provider][provider-text] | [rules.go][i18n-rules-go], [plurals.go][i18n-plurals], [template_fields.go][i18n-fields], [plurals test][i18n-plurals-test], [fields test][i18n-fields-test] |
| S23 | Render plural messages with N, Size, or Duration, never with T | [i18n.go][i18n] | [i18n test][i18n-test], [plural guard][script-test], partial: paths that run |
| S24 | Format numbers, sizes, durations, and dates with i18n | [i18n.go][i18n] | Prose only |
| S25 | Translated text sets its own width | [i18n.go][i18n] | Prose only |
| S26 | Clip command-line and variable values before a refusal quotes them | [i18n.go][i18n] | [Long values scenario][long-values] |
| S52 | The kit, signoff, release, acceptance, and the TLC runner build each environment with `NewOwnedRun`. Only the exact readers of [Analyzers][analyzers] may read the whole caller environment in the owned package trees | [Owned runs][owned-runs] | [owned_run.go][owned-run], [callerenv][callerenv], [isolation test][isolation-test], [acceptance.go][acceptance], [models.go][models], [template recipes test][recipes-test], partial: a program with no `Env` inherits its caller |
| S53 | Each action of the export program returns one result, whose answer, notices, and exit code one writer delivers | [Owned runs][owned-runs] | [result.go][result], [result test][result-test], [isolation test][isolation-test], [template recipes test][recipes-test] |
| S54 | `## Publication` of `spec.md` declares each mode of each command that may write a user file. A passing check proves each obligation, or a reason covers it | [Publication declaration][publication-contract] | [publication.go][publication], [publication_row.go][publication-row], [publication_report.go][publication-report], [publication test][publication-test], [predicts test][predicts-test], [template recipes test][recipes-test], partial: the reviewer accepts each reason |
| S55 | A successful dry run changes no file, and predicts the destination and the overwrite choice of its run | [Scenario commands][scenario-commands] | [predicts.go][predicts], [publication test][publication-test], [predicts test][predicts-test], partial: only Linux removes an ability of the destination, with `without` of [S61](publication.md) |
| S66 | Every update program gets an explicit environment without any caller `GIT_*` setting, including Git that Copier starts | [Update a provider][update-contract] | [update.go][update], [poisoned update test][update-test], [callerenv scope test][callerenv-scope] |
| S71 | A running command that sets `user_writes` to `true` offers a dry run | [Global flags][flags] | [Manifest check][dry], [manifest scenario][dry-test] |
| S72 | Translations use canonical BCP 47 tag names, hold no extra keys, and leave no text in English outside glossary or explicit exceptions | [Text of a provider][provider-text] | [rules.go][i18n-rules-go], [english.go][i18n-english], [glossary.toml][i18n-glossary], [Rules test][i18n-rules], [plurals test][i18n-plurals-test] |
| S73 | Releases require all released translations across core, SDK, and first-party providers with no missing or stale entries | [Text of a provider][provider-text] | [release.go][i18n-release], [release test][i18n-release-test], [catalogs][catalogs-cmd], [release-check.sh][release-check], [release-check-test.sh][release-check-test] |
| S74 | `i18n.Load` reads `en.toml` and loads other languages or `en-XA` lazily. `Match` stays within the same language and script | [Configuration][config-contract] | [i18n.go][i18n], [match.go][i18n-match], [i18n test][i18n-test], [match test][i18n-match-test] |

[analyzers]: ../contract/analyzers.md
[update-contract]: ../contract/update-a-provider.md
[update]: ../../../sdk/providerrepo/update.go
[update-test]: ../../../sdk/providerrepo/update_environment_test.go
[callerenv-scope]: ../../../sdk/analysis/callerenv/scope_test.go
[agents]: ../../../AGENTS.md
[contract-codes]: ../../../sdk/contract/codes.go
[contract-spec]: ../../../sdk/contract/spec_test.go
[parity]: ../../../sdk/contract/parity_test.go
[verdict]: ../../../sdk/contract/verdict_test.go
[provider]: ../../../sdk/provider/provider.go
[bundled]: ../../../testdata/script/bundled_provider.txtar
[ncly-main]: ../../../cmd/ncly/main_test.go
[program-test]: ../../../sdk/provider/program_test.go
[wrap]: ../../../testdata/providers/hello/testdata/script/wrap.txtar
[wrap-stop]: ../../../testdata/providers/hello/testdata/script/wrap_stop.txtar
[repo-install]: ../../../sdk/providerrepo/install.go
[repo-main]: ../../../sdk/providerrepo/cmd/providerrepo/main.go
[repo-program]: ../../../sdk/providerrepo/program.go
[recipes-test]: ../../../scripts/template-recipes-test.sh
[repo-test-main]: ../../../sdk/providerrepo/test/main.go
[repo-test]: ../../../sdk/providerrepo/test.go
[isolation-test]: ../../../sdk/providertest/isolation_test.go
[i18n]: ../../../sdk/i18n/i18n.go
[i18n-rules]: ../../../sdk/i18n/rules_test.go
[i18n-rules-go]: ../../../sdk/i18n/rules.go
[i18n-test]: ../../../sdk/i18n/i18n_test.go
[script-test]: ../../../cmd/ncly/script_test.go
[long-values]: ../../../testdata/script/long_values.txtar
[owned-run]: ../../../sdk/providerrepo/owned_run.go
[owned-runs]: ../contract/owned-runs.md
[callerenv]: ../../../sdk/analysis/callerenv/callerenv.go
[acceptance]: ../../../sdk/providerrepo/acceptance.go
[result]: ../../../sdk/providerrepo/result.go
[result-test]: ../../../sdk/providerrepo/result_test.go
[publication-contract]: ../contract/publication.md
[scenario-commands]: ../contract/scenario-commands.md
[publication]: ../../../sdk/providertest/publication.go
[publication-row]: ../../../sdk/providertest/publication_row.go
[publication-report]: ../../../sdk/providertest/publication_report.go
[predicts]: ../../../sdk/providertest/predicts.go
[publication-test]: ../../../sdk/providertest/publication_test.go
[predicts-test]: ../../../sdk/providertest/predicts_test.go
[models]: ../../../sdk/providerrepo/models.go
[flags]: ../contract/global-flags.md
[dry]: ../../../sdk/contract/manifest_commands.go
[dry-test]: ../../../testdata/script/manifest_dry_run.txtar
[provider-text]: ../contract/text-of-a-provider.md
[config-contract]: ../contract/configuration.md
[i18n-english]: ../../../sdk/i18n/english.go
[i18n-glossary]: ../../../sdk/i18n/glossary.toml
[i18n-plurals]: ../../../sdk/i18n/plurals.go
[i18n-plurals-test]: ../../../sdk/i18n/plurals_test.go
[i18n-fields]: ../../../sdk/i18n/template_fields.go
[i18n-fields-test]: ../../../sdk/i18n/template_fields_test.go
[i18n-release]: ../../../sdk/i18n/release.go
[i18n-release-test]: ../../../sdk/i18n/release_test.go
[i18n-match]: ../../../sdk/i18n/match.go
[i18n-match-test]: ../../../sdk/i18n/match_test.go
[catalogs-cmd]: ../../../tools/cmd/catalogs/commands.go
[release-check]: ../../../scripts/release-check.sh
[release-check-test]: ../../../scripts/release-check-test.sh
