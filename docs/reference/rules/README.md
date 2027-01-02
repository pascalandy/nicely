# Core rule index

This folder answers one question: which check enforces each rule of core?
Core is owner A of [D068](../../north-star/decisions/D068-verification-map.md).
The [template rule index](../../../template/AGENTS/rule-index.md.jinja) and its [parts](../../../template/AGENTS/rule-index) hold the rules of owner B.

Each row gives its rule one enforcer, in the cell under **Enforced by**:

- Links to the files of its checks. A note `partial:` names what the check leaves to review
- `Prose only`, for a rule that waits for a check
- `Prose on purpose:`, then the judgment that keeps the rule in prose

`just test` checks both indexes, and `just status` counts their rules by enforcer.
A card that adds a check moves its rule up, as D068 says.
[N2][n2] set the initial 154-rule baseline at `ad40ebbd`. `just status` prints the live total.

| File | Rules |
|---|---|
| [session.md](session.md) | G01 to G23 and G25 of `AGENTS.md`, G24 of D081, and W01 to W05 of `RULES.md` |
| [preferences.md](preferences.md) | D01 to D26 of `dev-preferences.md`: mockups, docs, and Python |
| [landing.md](landing.md) | D27 to D46 of `dev-preferences.md`: reviews, merges, stacks, UATs, and releases |
| [principles.md](principles.md) | P01 to P32 of [Principles](../../north-star/3-principles.md) |
| [sdk.md](sdk.md) | S01 to S08 and S19 to S26: contract, provider, repository, and i18n. S52 to S53: owned runs and results. S54 to S55: publication. S66: update environments. S71: dry runs. S72: PDF outputs. S76 to S78 cover numeric bounds and answer schemas |
| [kit.md](kit.md) | S09 to S18 and K01 to K08: the provider test kit |
| [documentation.md](documentation.md) | S65: pinned documentation. S75: fenced examples |
| [models.md](models.md) | S56 to S58: the TLC runner |
| [acceptance.md](acceptance.md) | S59: acceptance cases of the kit |
| [runtime.md](runtime.md) | S27 to S51: platform, record, runner, tui, wrap, the fake child, and analysis. S68: handler cleanup reservation. S69: shared child streams. F01: file identity. F02: checked replacements. S70: the phases of a run. S73: child environments and path lookups |
| [verification.md](verification.md) | V01: private Linux keyring runs. V03 and V04: the provider review searches. V05: full proof for epic closure. V07: the reuse of a proof in CI. V08: the jobs of CI. V09: shared code in the affected tier. V10: check coverage and module tidiness. V11: provider programs. V12: command jobs. V13: Markdown readers. V14: test readers. V15: live proof schemas, exact checks, and trusted lookups. V16 to V18 cover offline checks and strict live review |
| [check-tiers.md](check-tiers.md) | No rule: what each check command runs |
| [publication.md](publication.md) | S60 to S64: the guard, `without`, `keeps`, and `holds` |
| [tool-graph.md](tool-graph.md) | T01 to T11: the tool graph of D079 |

## Support code

`just test` also reads each Go file of the kit, the repository gates, and the TLC runner, outside the tests.
An enforcer of an index links it, or this table says what it does.
At 7f3ae60e, `ledger_history.go` enforced rules that no row named until b3dc8b48.

| File | What it does |
|---|---|
| [providerrepo/install.go](../../../sdk/providerrepo/install.go) | Stages and publishes an install, and removes it |
| [providerrepo/recipes.go](../../../sdk/providerrepo/recipes.go) | Runs `just check` and `just contract` of a provider |
| [providerrepo/rule_index.go](../../../sdk/providerrepo/rule_index.go) | Counts the rules of the index of a provider for `just check` |
| [providerrepo/release_command.go](../../../sdk/providerrepo/release_command.go) | Runs the programs of a release with the environment of the child |
| [providerrepo/release_economy.go](../../../sdk/providerrepo/release_economy.go) | Measures the declared examples for the release receipt |
| [providerrepo/release_example.go](../../../sdk/providerrepo/release_example.go) | Reads the words of an example without a shell |
| [providerrepo/release_install.go](../../../sdk/providerrepo/release_install.go) | Runs the install block of `README.md` in scratch folders |
| [providerrepo/scenario.go](../../../sdk/providerrepo/scenario.go) | Runs one scenario for `just scenario` |
| [providerrepo/spec.go](../../../sdk/providerrepo/spec.go) | Reads spec lines and accepted limits for the kit and finish |
| [providerrepo/update.go](../../../sdk/providerrepo/update.go) | Runs `just update` |
| [providertest/install.go](../../../sdk/providertest/install.go) | Installs the built provider into the scratch folders of the kit |

[n2]: https://github.com/pascalandy/nicely-research/blob/main/synthesis/verification-map/analysis/N2-prose-triage.md
