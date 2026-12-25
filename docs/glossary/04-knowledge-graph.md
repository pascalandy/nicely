# Knowledge graph

## Core (core:)

### Sources

- Installed providers and their commands: `ncly describe --json`, never copied here
- Error codes and their exit codes: [Error codes](../reference/contract/error-codes.md) and `sdk/contract/codes.go`

### Facts

- Source: `providers/` and `cmd/ncly/` of this repository

```turtle
core:ncly a core:Core .
core:skillProvider a core:BundledProvider .
core:agentProvider a core:FirstPartyProvider .
core:transcriptProvider a core:FirstPartyProvider .
core:ncly core:hosts core:skillProvider .
```

- Source: `ExitOK` and `ExitTemporary` in `sdk/contract/codes.go`

```turtle
core:exitOk a core:ExitCode .
core:exitTemporary a core:ExitCode .
```

### Example: a provider named after its tool

```turtle
ex:jellyfin a core:ExternalProvider .
ex:jellyfin core:name ex:jellyfinName .
ex:jellyfinName a core:ProviderName .
ex:jellyfin core:distills ex:jellyfinApi .
ex:jellyfin core:manifest ex:jellyfinManifest .
ex:jellyfinManifest core:declares ex:itemList .
ex:itemList core:actsOn ex:jellyfinItem .
ex:itemList core:verb ex:list .
ex:itemList core:needs ex:jellyfinService .
ex:itemList core:offers core:DryRunMode .
ex:grant a core:Grant .
ex:grant core:gives ex:jellyfinKey .
ex:grant core:grantee ex:jellyfin .
ex:jellyfinKey core:service ex:jellyfinService .
ex:answer a core:Answer .
ex:answer core:ok true .
ex:answer core:exitsWith core:exitOk .
core:ncly core:hosts ex:jellyfin .
```

### Example: a power user injects a key with a secret broker

```turtle
ex:ageKey a core:MasterCredential .
ex:age a core:EncryptionTool .
ex:fnoxVault a core:Vault .
ex:fnox a core:SecretBroker .
ex:deepgramService a core:Service .
ex:deepgramKey a core:Key .
ex:deepgramKey core:service ex:deepgramService .
ex:ageKey core:unlocks ex:fnoxVault .
ex:age core:seals ex:fnoxVault .
ex:fnoxVault core:holdsSecret ex:deepgramKey .
ex:fnox core:readsVault ex:fnoxVault .
ex:fnox core:injects ex:deepgramKey .
ex:deepgramKey core:keySource core:EnvSource .
ex:deepgramGrant a core:Grant .
ex:deepgramGrant core:gives ex:deepgramKey .
ex:deepgramGrant core:grantee core:transcriptProvider .
```

### Counterexample: an ok answer with the retry exit

- Violates: G-answer-agrees-with-exit

```turtle
ex:badAnswer a core:Answer .
ex:badAnswer core:ok true .
ex:badAnswer core:exitsWith core:exitTemporary .
```

### Counterexample: two providers declare one command

- Violates: G-provider-adds-only

```turtle
ex:mlc core:manifest ex:mlcManifest .
ex:mlcManifest core:declares ex:itemList .
ex:jellyfin core:manifest ex:jellyfinManifest .
ex:jellyfinManifest core:declares ex:itemList .
```

## Distillation (distill:)

### Sources

- The progress record, the error map, and the live tests of a provider: its folder under `providers/`, once [D073](../explanation/decisions/D073-providers-in-the-repository.md) has its first pilot
- The facts of an intake: `intake.toml` of a provider repository, as [Build records](../reference/contract/build-records.md) defines
- The collections, the tools, their status, and their installs: the [tool graph](../tool-graph/README.md), never copied here

### Facts

- Source: the two pilots of [D073](../explanation/decisions/D073-providers-in-the-repository.md)

```turtle
distill:mediaLibraryCleaner a distill:Tool .
distill:jellyfinApi a distill:Tool .
```

### Example: the first pilot

```turtle
ex:pilot a distill:Distillation .
ex:pilot distill:reads distill:mediaLibraryCleaner .
ex:pilot distill:intake ex:intake .
ex:intake distill:records ex:fact .
ex:fact distill:kind distill:Sourced .
distill:mediaLibraryCleaner distill:operation ex:propose .
ex:index distill:indexes distill:mediaLibraryCleaner .
ex:index distill:lists ex:propose .
ex:propose distill:status distill:Tested .
ex:liveTest a distill:LiveTest .
ex:liveTest distill:proves ex:propose .
ex:errorMap distill:covers distill:mediaLibraryCleaner .
ex:review a distill:ReadinessReview .
ex:review distill:reviews ex:pilot .
ex:review distill:verdict distill:Ready .
ex:pilot distill:yields ex:mlc .
ex:propose distill:becomes ex:planCommand .
```

### Example: a tool that serves two collections

```turtle
ex:graph a distill:ToolGraph .
ex:graph distill:holds ex:video .
ex:graph distill:holds ex:audio .
ex:ffmpeg a distill:Candidate .
ex:ffmpeg distill:collections ex:video .
ex:ffmpeg distill:collections ex:audio .
ex:ffmpeg distill:with ex:brew .
ex:handbrake a distill:Tool .
ex:handbrake distill:collections ex:video .
ex:videoProvider core:distills ex:handbrake .
```

### Counterexample: an index row of another tool

- Violates: G-index-lists-own-operations

```turtle
distill:jellyfinApi distill:operation ex:itemGet .
ex:index distill:indexes distill:mediaLibraryCleaner .
ex:index distill:lists ex:itemGet .
```

### Counterexample: an install chain that loops

- Violates: G-tool-graph-edges

```turtle
ex:rembg distill:with ex:uv .
ex:uv distill:with ex:rembg .
```

## Runs (run:)

### Sources

- Run records: Nicely's state folder, read with `ncly run list` and `ncly run view`

### Example: a recorded transcript

```turtle
ex:operation a run:Operation .
ex:operation run:writes ex:record .
ex:record run:id ex:runId .
ex:record run:declares run:Paid .
ex:record run:references ex:transcriptFile .
ex:dryRun a run:DryRun .
ex:dryRun run:simulates ex:operation .
ex:resume a run:Resume .
ex:resume run:continues ex:record .
```

## Agents (agent:)

### Sources

- Profiles: the shared config, `config.toml`

### Facts

- Source: [D018](../explanation/decisions/D018-agent-extension.md) for Codex, and [XT-106](../reference/ideas.md#deferred-work) for the parked harnesses

```turtle
agent:codex a agent:Harness .
agent:claudeCode a agent:Harness .
agent:pi a agent:Harness .
agent:openCode a agent:Harness .
agent:grok a agent:Harness .
```

### Example: a reviewer in Codex

```turtle
ex:reviewer a agent:Agent .
ex:reviewer agent:runsIn agent:codex .
ex:profile agent:harness agent:codex .
ex:profile agent:model "test-model" .
ex:nicelySkill agent:teaches ex:reviewer .
core:transcriptProvider agent:ships ex:transcriptSkill .
```

## Planning (plan:)

### Sources

- Active waves: `plan/01-project.md` (Rolling Wave Planning)
- Deferred ideas: `docs/reference/ideas.md`, audited with `just docs-audit`

### Facts

- Source: [decisions/](../explanation/decisions/README.md) and [principles.md](../explanation/principles.md)

```turtle
plan:d064 a plan:Decision .
plan:d071 a plan:Decision .
plan:d072 a plan:Decision .
plan:m23 a plan:Milestone .
plan:principle8 a plan:Principle .
plan:d071 plan:revises plan:d064 .
plan:d071 plan:retires plan:m23 .
plan:principle8 plan:cites plan:d072 .
```

### Example: an item and its card

```turtle
ex:item a plan:Item .
ex:item plan:holds ex:card .
ex:card a plan:Card .
```
