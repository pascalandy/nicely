# Contract, provider, repository, kit, and i18n

This part of the [core rule index](README.md) holds S01 to S26, the rules of SDK package comments. It also holds S52 to S53 of COR-104-T3 and S54 to S55 of COR-104-T6. S66 covers update environments. S71 covers dry runs. [Documentation](documentation.md) holds S65 for pinned documentation. [Formal models](models.md) holds S56 to S58 of COR-104-T8.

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
| S09 | A provider repository runs the kit from one Go test | [providertest.go][kit] | [Kit test][kit-test], partial: nothing refuses a deleted call |
| S10 | The kit checks the links of the manifest, the skill, the spec, the scenarios, and the version | [providertest.go][kit] | [Kit test][kit-test], [links.go][links] |
| S11 | Build the pinned host and the provider, install them in scratch, then run examples and scenarios | [providertest.go][kit] | [providertest.go][kit], [build.go][kit-build], [kit test][kit-test], [examples test][examples-test] |
| S12 | Credit coverage only for checked JSON answers or declared text results | [providertest.go][kit] | [scenario.go][kit-scenario], [calls test][calls-test] |
| S13 | Scenarios use the commands of the kit, which check answers, exits, and protected pairs | [providertest.go][kit] | [Answer schema][answer-schema], [kit test][kit-test], [paired test][paired-test], [protect test][protect-test] |
| S14 | Scenarios get scratch HOME and XDG folders, sentinel keys, no keychain bus, and no caller providers | [providertest.go][kit] | [providertest.go][kit], [isolation test][isolation-test], [install test][kit-install-test], partial: absolute paths stay readable |
| S15 | The kit imports no internal package of core | [providertest.go][kit] | [Lint config][golangci], partial: test files are exempt |
| S16 | Build the host, the provider, and the fake child from Go source | [providertest.go][kit], [fake/main.go][fake] | [build.go][kit-build], [kit test][kit-test] |
| S17 | Copy each program to its run location, and never hard-link it | [providertest.go][kit] | Prose only |
| S18 | Each failure of the kit names the file, the missing link, and the fix | [providertest.go][kit] | [Kit test][kit-test], partial: its negative fixtures |
| S19 | Each catalog entry has a description for translators | [i18n.go][i18n], [AGENTS.md][agents] | [Rules test][i18n-rules], [rules.go][i18n-rules-go] |
| S20 | Catalog IDs start with their domain | [i18n.go][i18n] | [rules.go][i18n-rules-go], [rules test][i18n-rules], partial: core prefixes |
| S21 | Never use a message ID again for another meaning | [i18n.go][i18n] | Prose only |
| S22 | A message with a number has plural forms | [i18n.go][i18n] | [Rules test][i18n-rules], [rules.go][i18n-rules-go] |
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
[kit]: ../../../sdk/providertest/providertest.go
[kit-build]: ../../../sdk/providertest/build.go
[fake]: ../../../sdk/providertest/fake/main.go
[kit-test]: ../../../sdk/providertest/providertest_test.go
[links]: ../../../sdk/providertest/links.go
[examples-test]: ../../../sdk/providertest/examples_test.go
[kit-scenario]: ../../../sdk/providertest/scenario.go
[calls-test]: ../../../sdk/providertest/calls_test.go
[answer-schema]: ../../../sdk/providertest/answer_schema.go
[paired-test]: ../../../sdk/providertest/paired_test.go
[protect-test]: ../../../sdk/providertest/protect_test.go
[isolation-test]: ../../../sdk/providertest/isolation_test.go
[kit-install-test]: ../../../sdk/providertest/install_test.go
[golangci]: ../../../.golangci.yml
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
