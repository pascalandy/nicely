# Contract

This file and its parts are the contract that every command follows, core's and each provider's. The contract covers what humans and agents type, what core and a provider exchange, and what scripts parse. Core's commands live in [core-spec.md](core-spec.md), and each provider's in its own spec, such as [transcript's](../../providers/transcript/spec.md). The code tables retain frozen history and name backlog items for future entries.

## Primitives

Every command and every provider composes these primitives. Each belongs to one or both scopes of the contract, as [D040](../explanation/decisions/D040-wire-contract.md) decides. The agent contract is what a caller of the CLI types and parses. The wire contract is what core and a provider exchange. Each primitive is defined once, in the section that the table links.

| Primitive | Scope | Defined in |
|---|---|---|
| Domain, resource, and verb | Agent contract | [Usage](contract/usage.md) |
| Flag | Agent contract | [Global flags](contract/global-flags.md) |
| Manifest | Wire contract | [Manifest](contract/manifest.md) and [Command descriptions](contract/command-descriptions.md) |
| Environment | Wire contract | [Programs that ncly runs](contract/programs-that-ncly-runs.md) |
| Answer | Both | [Output](contract/output.md) |
| Exit code | Both | [Exit codes](contract/exit-codes.md) |
| Run record | Wire contract | [Record format](contract/record-format.md) |

## Parts

Each part is one file, in reading order.

- [Usage](contract/usage.md)
- [Global flags](contract/global-flags.md)
- [Modes](contract/modes.md)
- [Output](contract/output.md)
- [Compatibility](contract/compatibility.md)
- [Retry safety](contract/retry-safety.md)
- [Exit codes](contract/exit-codes.md)
- [Error codes](contract/error-codes.md)
- [Configuration](contract/configuration.md)
- [Command descriptions](contract/command-descriptions.md)
- [Providers](contract/providers.md)
  - [Provider identity](contract/provider-identity.md)
  - [Discovery](contract/discovery.md)
  - [Manifest](contract/manifest.md)
  - [Valid manifest](contract/valid-manifest.md)
  - [Text of a provider](contract/text-of-a-provider.md)
  - [Dispatch](contract/dispatch.md)
  - [Commands that core calls](contract/commands-that-core-calls.md)
  - [Completion values](contract/completion-values.md)
  - [Status command](contract/status-command.md)
  - [Required programs](contract/required-programs.md)
  - [Answer check](contract/answer-check.md)
  - [SDK](contract/sdk.md)
    - [Wrapped programs](contract/wrap.md)
    - [Test kit](contract/test-kit.md)
      - [Direct handler tests](contract/direct-handler-tests.md)
      - [Manifest examples](contract/manifest-examples.md)
      - [Scenario commands](contract/scenario-commands.md)
      - [Spec IDs](contract/spec-ids.md)
      - [Generic cases](contract/generic-cases.md)
      - [Publication declaration](contract/publication.md)
      - [Acceptance cases](contract/acceptance-cases.md)
      - [Publication helpers](contract/publication-helpers.md)
  - [Provider repository](contract/provider-repository.md)
    - [Finish gate](contract/finish-gate.md)
    - [Build records](contract/build-records.md)
    - [Distillation records](contract/distillation-records.md)
    - [Distillation attempts](contract/distillation-attempts.md)
    - [Distillation status](contract/distillation-status.md)
    - [Offline distillation checks](contract/distillation-offline.md)
    - [Distillation live plan](contract/distillation-live.md)
    - [Distillation verdict](contract/distillation-verdict.md)
    - [Distillation record examples](contract/distillation-examples.md)
    - [Update a provider](contract/update-a-provider.md)
    - [Analyzers](contract/analyzers.md)
    - [Owned runs](contract/owned-runs.md)
    - [Formal models](contract/formal-models.md)
- [Operations](contract/operations.md)
  - [Records and evidence](contract/records-and-evidence.md)
  - [Record format](contract/record-format.md)
  - [Inspection and explicit resume](contract/inspection-and-explicit-resume.md)
  - [Run IDs](contract/run-ids.md)
  - [Dry-run answer](contract/dry-run-answer.md)
- [Keys](contract/keys.md)
- [Grants](contract/grants.md)
- [Programs that ncly runs](contract/programs-that-ncly-runs.md)
- [Observability](contract/observability.md)
