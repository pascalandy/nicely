# Guardrails

## Core (core:)

- G-answer-agrees-with-exit: an answer is `ok` only with exit code 0, and only exit 75 permits an automatic retry
  - Type: invariant
  - Scope: `core:Answer`
  - Formal: answer.ok == (answer.exit == 0)
  - On violation: block
  - Enforced by: `contract.CheckAnswer`, `TestTheAnswerCheckAndAnswerSchemaAgree`
  - Why: an agent acts on the exit code, so a wrong one repeats a paid call or stops a good one
- G-doctor-installs-nothing: doctor checks the machine and installs nothing. A failed check names its fix in its hint
  - Type: policy
  - On violation: block
  - Enforced by: documented only
  - Why: [principle 6](../north-star/3-principles.md#6-check-everything-and-install-only-with-consent). A human applies each fix, or an agent with the end user's consent
- G-grant-per-provider: a provider receives a key only after a human grants that key to that provider at its path
  - Type: policy
  - On violation: block
  - Enforced by: `keyVars`, `testdata/script/grant_dispatch.txtar`
  - Why: [principle 5](../north-star/3-principles.md#5-keys-stay-with-the-human) and D030. A provider is trusted code, but each key reaches it one grant at a time
- G-keys-out-of-logs: no key appears in a log, a run record, or a commit
  - Type: policy
  - On violation: block
  - Enforced by: `.gitleaks.toml`, through `lefthook.yml` on staged commits and `just gitleaks` on the history in `just check`
  - Why: RULES.md asks it, and a key in a log leaves the keychain for good
  - Note: for logs and run records, documented only
- G-provider-adds-only: a provider declares commands only under its own root, and never replaces or changes another command
  - Type: invariant
  - Scope: `core:Provider`
  - On violation: block
  - Enforced by: `testdata/script/provider_discovery.txtar`, `testdata/script/provider_shared_conflicts.txtar`
  - Why: [principle 13](../north-star/3-principles.md#13-providers-add-never-change) and D044. Two owners of one command would make dispatch ambiguous
- G-provider-named-after-tool: a provider takes its tool's name in one word. A first-party provider that spans several tools takes a job name
  - Type: policy
  - On violation: human review
  - Enforced by: documented only
  - Why: D071. An agent that knows the tool finds the provider under the same word
  - Note: the contract keeps `domain` and `name`, and forbids tool names, until the contract change
- G-vault-secrets-stay-human: no provider that accesses a vault, password manager, or secret broker exposes plaintext secrets or master credentials to an agent
  - Type: policy
  - Scope: `core:Provider`, `core:Vault`, `core:PasswordManager`, `core:SecretBroker`
  - On violation: block
  - Enforced by: documented only
  - Why: [principle 5](../north-star/3-principles.md#5-keys-stay-with-the-human) keeps keys and master credentials with the human. These providers expose metadata, diagnostics, file encryption, or human-triggered injection only

## Distillation (distill:)

- G-fact-fields-by-kind: a sourced fact names its source, its revision, and the part read. An unknown fact names the spec ID of an open line
  - Type: shape
  - On violation: block
  - Enforced by: `intakeProblems`
  - Why: a link alone is no evidence of a read
- G-index-lists-own-operations: the progress record of a tool lists each job of that tool once, and nothing else
  - Type: invariant
  - Scope: `distill:ProgressRecord`
  - On violation: block
  - Enforced by: documented only
  - Why: one row per job shows what the provider still lacks, as in Alchemy's method
- G-index-row-evidence: a blocked row quotes the exact error. An out-of-scope row gives a reason from the closed list
  - Type: shape
  - On violation: block
  - Enforced by: documented only
  - Why: a row without its evidence hides work that remains
- G-reviewer-other-session: a readiness review runs in an independent session that differs from each author's session
  - Type: policy
  - On violation: block
  - Enforced by: documented only
  - Why: an author does not review its own work
  - Note: D069 (Git-notes session capture) was retired on 2026-12-10
- G-tested-needs-live-test: a row is `tested` only after a live test against the real tool passes
  - Type: provenance
  - On violation: block
  - Enforced by: documented only
  - Why: the live tool is the authority on what it does, before its documentation
- G-tool-graph-edges: in the tool graph, each `collections` entry names a collection, each `with` names a tool, and no install chain loops
  - Type: invariant
  - Scope: `distill:ToolGraph`
  - On violation: block
  - Enforced by: `toolProblems`, `TestCheckRefusesEachBrokenGraph`
  - Why: D079. An edge that reaches no node hides a tool from its collection or from its install chain
- G-tool-status-names-provider: a tool is `distilled` only with the name of its provider, and a candidate names none
  - Type: shape
  - On violation: block
  - Enforced by: `toolProblems`, `TestCheckRefusesEachBrokenGraph`
  - Why: D079. The status says what remains to do, so it must agree with the provider
- G-verdict-agrees-with-findings: Ready leaves no unfixed block or warn finding and no stated limit. Ready with stated limits leaves no unfixed block finding, and each unfixed warn is an accepted limit
  - Type: shape
  - On violation: block
  - Enforced by: `verdictProblems`
  - Why: issues #409 and #417 found verdicts that their findings did not support

## Runs (run:)

- G-dry-run-changes-nothing: a dry run shares preparation with execution and writes nothing outside Nicely's cache
  - Type: policy
  - On violation: block
  - Enforced by: `sdk/providertest/paired.go`, `sdk/providertest/predicts.go`
  - Why: [principle 4](../north-star/3-principles.md#4-safe-by-default) and D034. An agent dry-runs a command to learn what it would do
  - Note: partial, because each scenario chooses its cases
- G-no-unsafe-repeat: a repeated call with the same run ID never repeats an effect that is not safe to repeat
  - Type: policy
  - On violation: block
  - Enforced by: `RESUME_UNSAFE`, `agent_run_boundaries.txtar`, `transcript_replay.txtar`
  - Why: an uncertain paid result never permits a second charge
  - Note: partial, because each recorded provider checks its own replay. `safeToRepeat` only gates exit 75

## Agents (agent:)

- G-agent-acts-on-code: an agent acts on `code`, `next`, and the exit code, and never on `message` or `hint`
  - Type: policy
  - On violation: warn
  - Enforced by: documented only
  - Why: [principle 3](../north-star/3-principles.md#3-a-stable-agent-contract). Translation changes the text, and never the code
- G-human-logs-in-keys: an agent never logs in or grants a key. It relays the hint, and the human runs the command in a terminal
  - Type: policy
  - On violation: block
  - Enforced by: `TERMINAL_REQUIRED`
  - Why: [principle 5](../north-star/3-principles.md#5-keys-stay-with-the-human). Keys stay with the human
  - Note: `TERMINAL_REQUIRED` guards `grant` and an interactive `login`. A key piped to `login --stdin` is documented only

## Planning (plan:)

- G-doc-truth-parity: `docs/reference/providers.md`, `docs/reference/commands.md`, active docs, and startup reading match live manifests and budgets
  - Type: shape
  - On violation: block
  - Enforced by: `checkDocTruth`
  - Why: user docs and agent startup files stay synchronized with repository code and manifests
- G-decision-has-index-row: a decision file is `D0NN-<slug>.md`, starts with `# D0NN <title>`, and has a row in the index
  - Type: shape
  - On violation: block
  - Enforced by: `checkDecisions`
  - Why: agents find a decision through the index of decisions/README.md
