# AGENTS.md

## Start a session

1. Read [RULES.md](RULES.md) and each Every session row in [Find what you need](#find-what-you-need).
2. Read your brief or task links. Take rules only from files linked here or in your task.
3. When your brief assigns no specific issue or task, check [the plan](plan/01-project.md) for the active wave.

## Find what you need

| Question | File | Read when | Add to it when |
|---|---|---|---|
| What is Nicely, and how do agents use it? | [vision.md](docs/explanation/vision.md) | Every session | Purpose or audience changes |
| Where is a doc page, and where does a new one go? | [INDEX.md](docs/INDEX.md) | Changing docs | A page is added or moved |
| Which rules shape every design choice? | [principles.md](docs/explanation/principles.md) | Every session | Pascal changes a principle, with its decision |
| Where does each part live, and who owns it? | [architecture.md](docs/reference/architecture.md) | Changing code or packages | Layer, part, package, or domain appears |
| How does Pascal want changes made? | [dev-preferences.md](docs/reference/dev-preferences.md) | Changing docs, PRs, or releases | Pascal states a new preference |
| What does a word mean? | [glossary/](docs/glossary/README.md) | A word is unclear | Before the first use of a new term |
| Which rules does every command follow? | [contract.md](docs/reference/contract.md) | Card links a section | Adds a primitive, verb, flag, code, or format |
| What do core's commands do? | [core-spec.md](docs/reference/core-spec.md) | Card links a section | Adds or changes a core command |
| What does a provider do? | `providers/<name>/spec.md` | Card links a section | Adds or changes a provider command |
| How do I add a provider? | [Guide](docs/how-to/official-provider.md) | Distilling | Workflow changes |
| Why does a rule exist? | [decisions/](docs/explanation/decisions/README.md) | A rule blocks your card | A rule is chosen, changed, or replaced |
| How is the plan made? | [Plan](plan/01-project.md), [ideas](docs/reference/ideas.md) | Active wave or deferred ideas | Waves or deferred ideas change |
| How is a scenario written? | [scenarios](testdata/script/README.md) | Step 2 of a card | A card changes how a scenario is written |
| How is a card proven on the real `ncly`? | [verify-nicely](.agents/skills/verify-nicely/SKILL.md) | Step 6 of a card | A card changes or adds a feature |
| How is a release made? | [release-nicely](.agents/skills/release-nicely/SKILL.md) | Your merge ships an item or fixes a release | The release steps change |
| Accept a UAT? | [qa/](docs/qa/README.md) | A UAT is assigned | A UAT ends |
| Where does a new rule go? | The file whose question it answers | Before you write a rule | Never in this file |
| Where does a new check go? | [D067](docs/explanation/decisions/D067-share-verification-rules.md) | Before you add a check | The placement rule changes |
| Which check enforces a rule? | [rules/](docs/reference/rules/README.md) | Before you add a rule or a check | A rule or its enforcer changes |

Put each page in the `docs/` folder of its [type](docs/INDEX.md#place-a-page).

For epic closure, follow [verification.md](docs/reference/rules/verification.md#close-an-epic).

## Work on a card

Work the active wave task in [the plan](plan/01-project.md), or an issue Pascal assigns outside the plan. For work waiting on Pascal, prepare what it asks if nobody has, tell Pascal, and stop once no agent work can start.

Copy this checklist into the pull request, and tick each step or mark it `n/a` with a reason.

```
- [ ] 1. Spec: the sections that the card reads cover every command, flag, JSON key, and error code you add or change
- [ ] 2. Scenario: each scenario that the card proves fails for the missing behavior
- [ ] 3. Code: those scenarios pass
- [ ] 4. Text: each new user-facing string is a catalog entry with a description
- [ ] 5. Checks: `just check` passes
- [ ] 6. Verify: an agent that did not write the change runs verify-nicely on each feature that the card affects, and the pull request quotes its evidence
- [ ] 7. Docs: user docs and the task or card reflect every visible change, and a skill teaches any new command
- [ ] 8. Sign off: `just signoff` passes, or `just signoff-layers` for a stack
```

| [Enforcer](docs/reference/rules/session.md) | Rules |
|---|---|
| `just check` in CI, `just signoff` | Card steps 3, 5, and 8, this file's size |
| `just test` | Spec commands and flags, doc truth, counts, waits, and startup reading budget |
| `sdk/runner`, `sharedstream`, review test | How a child ends, who reads its streams, review searches |
| An independent reviewer | Other rules, card steps 2, 4, 6, 7. One card per PR. Write and fix specs first. [Code](#code) |
| Nobody | Session step 1. Run `lefthook install` per clone. Sign off through a recipe, not `gh signoff`. Stop after three failures |

## Code

Follow the [code map](docs/reference/architecture.md#code-map) and each package comment of `sdk/`.
