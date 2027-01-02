# Design principles

This part of the [core rule index](README.md) holds the rules of [Principles][principles].

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| P01 | Commands use a grammar that starts with the domain, and domain help | [Principles][principles] | [Spec test][spec-test], [shared domains scenario][shared-domains], partial: declared names |
| P02 | Use one verb for each action across domains, and reshape an incoming script to that grammar | [Principles][principles] | Prose only |
| P03 | Interactive forms and calls without input share one implementation and give the same result | [Principles][principles], [command.go][command] | [command.go][command], [form scenario][form] |
| P04 | A missing value without input fails with exit 2, and its hint is a full command | [Principles][principles] | [Usage scenario][usage], [form scenario][form] |
| P05 | Machine identifiers stay in English, and agents branch on stable codes, exits, and next words | [Principles][principles] | [Parity test][parity], [language scenario][language], partial: choices of agents |
| P06 | Machine values keep their types, units, values, meanings, and version compatibility | [Principles][principles] | [Compatibility test][compat], partial: listed consumer cases |
| P07 | A writing command and its dry run share their preparation | [Principles][principles] | [Kit `refuses`][paired], [its test][paired-test], partial: scenarios choose the cases |
| P08 | Overwrite or delete only with force, or with consent at a terminal | [Principles][principles] | [Auth login][auth-login], [auth form][auth-form], partial: each handler needs cases |
| P09 | The first command that deletes a user file sends it to OS trash through the SDK, per [COR-629][trash]. `trashcli put` is the one exception, per [D088][trash-cli] | [Principles][principles] | Prose only |
| P10 | Each effect is safe to retry, and a named completed run replays without new effects | [Principles][principles] | [Agent run boundaries][agent-run], [transcript replay][replay], partial: recorded commands |
| P11 | Give outside text to an agent only with its tools off | [Principles][principles] | Prose only |
| P12 | Never call a check after execution a prevention of writes | [Principles][principles] | Prose only |
| P13 | Keys stay in the keychain or the environment, never in flags, config, the repository, or a binary | [Principles][principles] | [Auth login][auth-login], [gitleaks rules][gitleaks], partial: no scan of binaries |
| P14 | On a missing key, relay the hint and leave login to the human | [Principles][principles] | Prose only |
| P15 | A provider gets a key only after a grant by a human | [Principles][principles] | [Grant scenario][grant], [wrap scenario][wrap], partial: a grant file proves no author |
| P16 | Doctor checks tools and keys, installs nothing, and gives a fix for each failed check | [Principles][principles] | [Doctor core][doctor-core], [doctor probe][doctor-probe], [doctor auth][doctor-auth] |
| P17 | Each human string comes from a catalog, in English for Nicely, and a custom provider owns its translations | [Principles][principles], [i18n.go][i18n] | [Catalog rules test][i18n-rules], [declarations test][provider-test], partial: no scan of literals |
| P18 | Ship the pseudo-locale, and pass `NCLY_LANG` to providers | [Principles][principles] | [Pseudo test][pseudo], [language scenario][language], [dispatch scenario][dispatch] |
| P19 | Core is Go, and a provider is Go with the SDK or TypeScript with Effect v4 | [Principles][principles] | [Template test][template-test], partial: fixtures can be shell |
| P20 | Embedded Python speaks only JSON to Go, and Go renders and translates human output | [Principles][principles] | [Protocol scenario][protocol], [protocol errors][protocol-errors], partial: the existing worker |
| P21 | A wrapped user worker can keep its own language | [Principles][principles] | [Template test][template-test], [wrap scenario][wrap] |
| P22 | Use XDG paths under `nicely` on macOS and Linux | [Principles][principles], [config.go][config] | [Config test][config-test] |
| P23 | Portable setup goes in the shared config, and the setup of one machine in the local config | [Principles][principles] | [Config test][config-test] |
| P24 | Import Go libraries and wrap other tools. Credit tools in help once sdk/wrap supports it, per [COR-631][credit] | [Principles][principles] | Prose only |
| P25 | Each release ships the license notices of its dependencies | [Principles][principles] | [Archive check][archive], [its test][artifacts-test] |
| P26 | Build only what the card needs, and decide costly constraints before code forces a rewrite | [Principles][principles] | Prose only |
| P27 | Providers compose through `ncly` JSON commands, never through the code of another provider | [Principles][principles] | Prose only |
| P28 | A provider adds commands, and never replaces or changes another command | [Principles][principles] | [Shared conflicts scenario][conflicts], [manifest commands][manifest-commands], partial: other interference |
| P29 | Shared behavior goes to its owner in the code map, and domain steps under their provider root | [Principles][principles] | [Lint config][golangci], partial: semantic ownership |
| P30 | Add no provider hooks | [Principles][principles] | Prose only |
| P31 | Use the keyboard, and typed y/N confirmations that keep the question and the answer visible | [Principles][principles] | [Auth form][auth-form], [form scenario][form] |
| P32 | An agent installs a prerequisite only after the end user agrees, and leaves sudo, a grant, and a login to the human | [Principles][principles] | [Skill topics scenario][skill-topics], partial: the choice of an agent |

[principles]: ../../north-star/3-principles.md
[trash]: ../ideas.md#core-ideas
[trash-cli]: ../../north-star/decisions/D088-trash-cli-exception.md
[credit]: ../ideas.md#core-ideas
[spec-test]: ../../../internal/cli/spec_test.go
[shared-domains]: ../../../testdata/script/provider_shared_domains.txtar
[command]: ../../../sdk/command/command.go
[form]: ../../../testdata/script/form.txtar
[usage]: ../../../testdata/script/usage_validation.txtar
[parity]: ../../../sdk/contract/parity_test.go
[language]: ../../../testdata/script/language.txtar
[compat]: ../../../sdk/contract/compat_test.go
[paired]: ../../../sdk/providertest/paired.go
[paired-test]: ../../../sdk/providertest/paired_test.go
[auth-login]: ../../../testdata/script/auth_login.txtar
[auth-form]: ../../../testdata/script/auth_form.txtar
[agent-run]: ../../../providers/agent/testdata/script/agent_run_boundaries.txtar
[replay]: ../../../providers/transcript/testdata/script/transcript_replay.txtar
[gitleaks]: ../../../.gitleaks.toml
[grant]: ../../../testdata/script/grant_dispatch.txtar
[wrap]: ../../../testdata/providers/hello/testdata/script/wrap.txtar
[doctor-core]: ../../../testdata/script/doctor_core.txtar
[doctor-probe]: ../../../testdata/script/doctor_probe.txtar
[doctor-auth]: ../../../testdata/script/doctor_auth.txtar
[i18n]: ../../../sdk/i18n/i18n.go
[i18n-rules]: ../../../sdk/i18n/rules_test.go
[provider-test]: ../../../sdk/provider/provider_test.go
[pseudo]: ../../../sdk/i18n/pseudo_test.go
[dispatch]: ../../../testdata/script/provider_dispatch.txtar
[template-test]: ../../../scripts/template-test.sh
[protocol]: ../../../providers/transcript/testdata/script/transcript_protocol.txtar
[protocol-errors]: ../../../providers/transcript/testdata/script/transcript_protocol_errors.txtar
[config]: ../../../sdk/config/config.go
[config-test]: ../../../sdk/config/config_test.go
[archive]: ../../../tools/cmd/release-artifacts/archive.go
[artifacts-test]: ../../../tools/cmd/release-artifacts/main_test.go
[conflicts]: ../../../testdata/script/provider_shared_conflicts.txtar
[manifest-commands]: ../../../sdk/contract/manifest_commands.go
[golangci]: ../../../.golangci.yml
[skill-topics]: ../../../providers/skill/testdata/script/skill_topics.txtar
