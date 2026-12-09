# Ontology

## Core (core:)

### Classes

- Answer
  - Id: `core:Answer`
  - Kind: value
  - Attributes: ok `core:ok` (boolean)
  - Code: `contract.Answer`
  - Note: [Output](../contract/output.md) defines its keys
- Bundled provider
  - Id: `core:BundledProvider`
  - Kind: entity
  - Sub of: `core:Provider`
  - Note: core still starts it as a child process, as [D051](../decisions/D051-bundled-child-process.md) decides
- Check
  - Id: `core:Check`
  - Kind: value
  - Attributes: ID `core:checkId` (text), status `core:status` (text)
- Command
  - Id: `core:Command`
  - Kind: entity
  - Code: `contract.Command`
  - Note: [Usage](../contract/usage.md) defines its grammar
- Core
  - Id: `core:Core`
  - Kind: entity
  - Note: [core-spec.md](../core-spec.md) holds its commands
- Doctor
  - Id: `core:Doctor`
  - Kind: entity
  - Sub of: `core:Command`
- Execution mode
  - Id: `core:ExecutionMode`
  - Kind: enum
  - Values: dry run `core:DryRunMode`, recorded `core:RecordedMode`, resume `core:ResumeMode`
  - Code: `contract.Modes`
- Exit code
  - Id: `core:ExitCode`
  - Kind: value
  - Code: `contract.ExitCode`
  - Note: [Exit codes](../contract/exit-codes.md) maps each error code to one
- External provider
  - Id: `core:ExternalProvider`
  - Kind: entity
  - Sub of: `core:Provider`
- First-party provider
  - Id: `core:FirstPartyProvider`
  - Kind: entity
  - Sub of: `core:Provider`
- Grant
  - Id: `core:Grant`
  - Kind: entity
  - Attributes: path `core:path` (text)
  - Note: [Grants](../contract/grants.md) binds it to the path where discovery found the provider
- Key
  - Id: `core:Key`
  - Kind: value
  - Note: [Keys](../contract/keys.md) names its variable
- Manifest
  - Id: `core:Manifest`
  - Kind: value
  - Code: `contract.Manifest`
  - Note: [Manifest](../contract/manifest.md) defines its schema
- Problem
  - Id: `core:Problem`
  - Kind: value
  - Attributes: code `core:code` (text), next `core:next` (words)
  - Code: `contract.Problem`
- Provider
  - Id: `core:Provider`
  - Kind: aggregate
  - Note: [Providers](../contract/providers.md) holds its rules
- Provider name
  - Id: `core:ProviderName`
  - Kind: value
  - Note: [Provider identity](../contract/provider-identity.md) holds the current `domain` and `name` rules
- Resource
  - Id: `core:Resource`
  - Kind: value
- Service
  - Id: `core:Service`
  - Kind: value
- Status command
  - Id: `core:StatusCommand`
  - Kind: entity
  - Sub of: `core:Command`
  - Note: [Status command](../contract/status-command.md) defines it
- Tap
  - Id: `core:Tap`
  - Kind: entity
- Verb
  - Id: `core:Verb`
  - Kind: value
- Worker
  - Id: `core:Worker`
  - Kind: entity
  - Note: [Programs that ncly runs](../contract/programs-that-ncly-runs.md) defines it

### Relations

- Answer exits with Exit code
  - Id: `core:exitsWith`
  - Cardinality: 1
- Answer holds Problem
  - Id: `core:holds`
  - Cardinality: 0..*
- Command acts on Resource
  - Id: `core:actsOn`
  - Cardinality: 0..1
- Command has Verb
  - Id: `core:verb`
  - Cardinality: 1
- Command needs Service
  - Id: `core:needs`
  - Cardinality: 0..*
- Command offers Execution mode
  - Id: `core:offers`
  - Cardinality: 0..*
- Command performs `run:Operation`
  - Id: `core:performs`
  - Cardinality: 0..1
- Core hosts Provider
  - Id: `core:hosts`
  - Cardinality: 0..*
- Doctor reports Check
  - Id: `core:reports`
  - Cardinality: 0..*
- Doctor runs Status command
  - Id: `core:runs`
  - Cardinality: 0..*
- Grant gives Key
  - Id: `core:gives`
  - Cardinality: 1
- Grant goes to Provider
  - Id: `core:grantee`
  - Cardinality: 1
- Key belongs to Service
  - Id: `core:service`
  - Cardinality: 1
- Manifest declares Command
  - Id: `core:declares`
  - Cardinality: 1..*
- Provider distills `distill:Tool`
  - Id: `core:distills`
  - Cardinality: 0..*
  - Note: a provider named after its tool distills one. A job provider, such as `agent`, can span several
- Provider embeds Worker
  - Id: `core:embeds`
  - Cardinality: 0..*
- Provider has Manifest
  - Id: `core:manifest`
  - Cardinality: 1
- Provider has Provider name
  - Id: `core:name`
  - Cardinality: 1
- Tap carries Provider
  - Id: `core:carries`
  - Cardinality: 0..*

## Distillation (distill:)

### Classes

- Candidate
  - Id: `distill:Candidate`
  - Kind: entity
  - Sub of: `distill:Tool`
  - Derived: its status in the tool graph is `candidate`
- Collection
  - Id: `distill:Collection`
  - Kind: entity
- Distillation
  - Id: `distill:Distillation`
  - Kind: aggregate
  - Note: the `nicely-provider` skill performs it, as [D073](../decisions/D073-providers-in-the-repository.md) decides
- Error map
  - Id: `distill:ErrorMap`
  - Kind: value
- Fact
  - Id: `distill:Fact`
  - Kind: value
  - Attributes: kind `distill:kind`
  - Values: sourced `distill:Sourced`, inference `distill:Inference`, unknown `distill:Unknown`
  - Note: [Build records](../contract/build-records.md) defines its fields
- Intake
  - Id: `distill:Intake`
  - Kind: entity
- Job
  - Id: `distill:Job`
  - Kind: entity
  - Part of: `distill:Tool`
  - Attributes: status `distill:status`, reason `distill:reason` (text)
- Live test
  - Id: `distill:LiveTest`
  - Kind: event
- Progress record
  - Id: `distill:ProgressRecord`
  - Kind: aggregate
  - Values: missing `distill:Missing`, implemented `distill:Implemented`, tested `distill:Tested`, blocked `distill:Blocked`, out-of-scope `distill:OutOfScope`
- Readiness review
  - Id: `distill:ReadinessReview`
  - Kind: event
- Tool
  - Id: `distill:Tool`
  - Kind: entity
  - Attributes: access `distill:access`
  - Values: open `distill:Open`, account `distill:Account`, paid `distill:Paid`
  - Note: [D074](../decisions/D074-distillation-scope.md) sets the kinds of tool
- Tool graph
  - Id: `distill:ToolGraph`
  - Kind: aggregate
  - Note: [D079](../decisions/D079-tool-graph.md) sets its format
- Verdict
  - Id: `distill:Verdict`
  - Kind: enum
  - Values: ready `distill:Ready`, ready with stated limits `distill:ReadyWithLimits`, needs work `distill:NeedsWork`

### Relations

- Distillation reads Tool
  - Id: `distill:reads`
  - Cardinality: 1
- Distillation starts with Intake
  - Id: `distill:intake`
  - Cardinality: 1
- Distillation yields `core:Provider`
  - Id: `distill:yields`
  - Cardinality: 1
- Error map covers Tool
  - Id: `distill:covers`
  - Cardinality: 1
- Intake records Fact
  - Id: `distill:records`
  - Cardinality: 0..*
- Job becomes `core:Command`
  - Id: `distill:becomes`
  - Cardinality: 0..*
- Live test proves Job
  - Id: `distill:proves`
  - Cardinality: 1
- Progress record indexes Tool
  - Id: `distill:indexes`
  - Cardinality: 1
- Progress record lists Job
  - Id: `distill:lists`
  - Cardinality: 1..*
- Readiness review gives Verdict
  - Id: `distill:verdict`
  - Cardinality: 1
- Readiness review reviews Distillation
  - Id: `distill:reviews`
  - Cardinality: 1
- Tool graph holds Collection
  - Id: `distill:holds`
  - Cardinality: 1..*
- Tool has Job
  - Id: `distill:operation`
  - Cardinality: 1..*
- Tool installs with Tool
  - Id: `distill:with`
  - Cardinality: 0..*
  - Note: one per platform at most
- Tool serves Collection
  - Id: `distill:collections`
  - Cardinality: 1..*
  - Note: the first is its main collection

## Runs (run:)

### Classes

- Artifact
  - Id: `run:Artifact`
  - Kind: value
  - Code: `record.Artifact`
- Dry run
  - Id: `run:DryRun`
  - Kind: event
  - Note: [Dry-run answer](../contract/dry-run-answer.md) defines its answer
- Effect
  - Id: `run:Effect`
  - Kind: enum
  - Values: none `run:None`, repeatable `run:Repeatable`, non-repeatable `run:NonRepeatable`, paid `run:Paid`
  - Code: `record.Effect`
- Operation
  - Id: `run:Operation`
  - Kind: aggregate
  - Note: [Operations](../contract/operations.md) defines preparation
- Resume
  - Id: `run:Resume`
  - Kind: event
- Run ID
  - Id: `run:RunId`
  - Kind: value
  - Note: [Run IDs](../contract/run-ids.md) defines a call with a known one
- Run record
  - Id: `run:RunRecord`
  - Kind: entity
  - Code: `record.Record`
  - Note: [Record format](../contract/record-format.md) defines its keys

### Relations

- Dry run simulates Operation
  - Id: `run:simulates`
  - Cardinality: 1
- Operation writes Run record
  - Id: `run:writes`
  - Cardinality: 0..1
- Resume continues Run record
  - Id: `run:continues`
  - Cardinality: 1
- Run record declares Effect
  - Id: `run:declares`
  - Cardinality: 1..*
  - Note: one effect per step, the strongest that it can make
- Run record has Run ID
  - Id: `run:id`
  - Cardinality: 1
- Run record references Artifact
  - Id: `run:references`
  - Cardinality: 0..*

## Agents (agent:)

### Classes

- Agent
  - Id: `agent:Agent`
  - Kind: entity
- Harness
  - Id: `agent:Harness`
  - Kind: entity
- Profile
  - Id: `agent:Profile`
  - Kind: value
  - Attributes: model `agent:model` (text), effort `agent:effort` (text)
- Skill
  - Id: `agent:Skill`
  - Kind: entity

### Relations

- `core:Provider` ships Skill
  - Id: `agent:ships`
  - Cardinality: 0..1
- Agent runs in Harness
  - Id: `agent:runsIn`
  - Cardinality: 1
- Profile names Harness
  - Id: `agent:harness`
  - Cardinality: 1
- Skill teaches Agent
  - Id: `agent:teaches`
  - Cardinality: 0..*

## Planning (plan:)

### Classes

- Card
  - Id: `plan:Card`
  - Kind: entity
  - Part of: `plan:Item`
- Decision
  - Id: `plan:Decision`
  - Kind: entity
- Item
  - Id: `plan:Item`
  - Kind: aggregate
  - Note: [the backlog](../../backlog/README.md) defines its format and statuses
- Milestone
  - Id: `plan:Milestone`
  - Kind: entity
- Principle
  - Id: `plan:Principle`
  - Kind: entity
- UAT
  - Id: `plan:UAT`
  - Kind: event
  - Note: [docs/qa/](../../qa/README.md) holds its protocol and ledger

### Relations

- Decision retires Milestone
  - Id: `plan:retires`
  - Cardinality: 0..*
- Decision revises Decision
  - Id: `plan:revises`
  - Cardinality: 0..*
- Item holds Card
  - Id: `plan:holds`
  - Cardinality: 0..*
- Principle cites Decision
  - Id: `plan:cites`
  - Cardinality: 0..*
