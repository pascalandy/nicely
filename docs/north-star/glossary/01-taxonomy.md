# Taxonomy

## Core (core:)

### Providers

- Bundled provider
  - Def: a provider inside `ncly`, today only `skill`
- Default provider
  - Def: an external provider that ships with Nicely
- External provider
  - Def: an executable `ncly-<slug>` beside its manifest
- First-party provider
  - Def: a provider of this repository, such as `agent`
- Foundational provider
  - Def: a provider that other providers need
- Provider
  - Def: commands that a manifest adds to core, to teach agents and humans one tool or job
  - Avoid: extension and its bundled, default, external, or first-party forms; plugin; add-on; module
  - Is not: an Alchemy Provider, which reconciles declared state; a Pi extension
  - Why: D070 and D076. Wire names keep extension until contract version 2
- Provider name
  - Def: a provider's tool in one word, such as `jellyfin`, or a multi-tool first-party provider's job, such as `video`
  - Avoid: domain; extension name, slug, or root; named or whole-domain extension
  - Why: D071 merges the manifest's `domain` and `name` at the contract change
- Provider repository
  - Def: the Git repository of one external provider outside Nicely
  - Avoid: extension repository
- Provider template
  - Def: the Copier template of a provider repository
  - Avoid: extension template

### Commands

- Canonical arguments
  - Def: the form of a validated call that core passes to a provider
- Command
  - Def: a path of words under `ncly`, such as `ncly skill list`
- Command declaration
  - Def: the one description of a command, for help, completion, validation, and discovery
- Command that core calls
  - Def: a list or status command that core starts for completion or doctor
- Conditional program
  - Def: a program that only some calls need
- Ephemeral runner
  - Def: a program that fetches and runs a package, such as `uvx`
- Execution mode
  - Def: a way to run a command, offered under `modes`
  - Values:
    - dry_run: adds `--dry-run`
    - recorded: adds `--run-id`
    - resume: continues a recorded run
  - Is not: interactive mode
- Interactive mode
  - Def: the mode where `ncly` may ask questions
- List command
  - Def: a command whose verb is `list`
- Manifest
  - Def: `ncly-<slug>.toml`, which declares a provider's commands, effects, modes, and needs
- Non-interactive mode
  - Def: the mode where a missing value fails instead of asking
  - Avoid: headless mode
- Plain prompt
  - Def: a question that takes a typed line, such as `[y/N]`
  - Is not: a form
- Report command
  - Def: a command whose result is a report, such as `ncly doctor`
- Resource
  - Def: a kind of tool entity, such as `item` in `ncly jellyfin item list`
  - Is not: an Alchemy Resource, which Nicely does not reconcile
- Status command
  - Def: a provider's report command that doctor runs
  - Is not: `ncly auth status`
- Verb
  - Def: the action of a command, one word per action, such as `list`

### Contract

- Agent contract
  - Def: the part of the contract that callers rely on: commands, flags, answers, codes
- Answer
  - Def: the JSON object that a command prints under `--json`, with `ok` and any `errors`
- Contract
  - Def: the rules of every command and provider, in `contract.md`
- Environment
  - Def: the variables that a provider receives, granted keys included
- Exit code
  - Def: the number that a command exits with, which says who acts
- Next command
  - Def: the command that a problem's hint names, as words in `next`, only when it runs as is
  - Is not: a hint
- Problem
  - Def: one entry of `errors` or `warnings`, with its `code`
- Protocol failure
  - Def: an answer or exit code of a provider or an embedded program that breaks the contract
- Wire contract
  - Def: the part of the contract between core and a provider, from manifest to run records
  - Is not: an RPC protocol

### Keys and checks

- Check
  - Def: one result of doctor, with an ID such as `transcript.uv`
  - Is not: `just check`
- Doctor
  - Def: `ncly doctor`, which checks the machine and installs nothing
- Grant
  - Def: a human's permission for one provider at one path to receive one key
- Key
  - Def: the secret of a service, such as `DEEPGRAM_API_KEY`
  - Is not: an Alchemy Secret
  - Why: the codes `AUTH_MISSING` and `KEY_NOT_GRANTED` name it
- Optional key
  - Def: a key that a command declares but runs without
- Service
  - Def: the name under which `ncly auth` keeps one key, such as `deepgram`
  - Is not: a tool

<!-- The Publication and Look families, and the provider kinds, live in 01-taxonomy/ -->

### Architecture

- Analyzer
  - Def: a Go rule of `sdk/analysis`
- Claim
  - Def: a line `# spec: <id>` in a test
- Core
  - Def: the host at layer 3, never all of Nicely, which dispatches commands and knows no tool
- Engine
  - Def: transcript's Python program
- Handler
  - Def: the Go function that runs one command
- Owned run
  - Def: a run whose folder `providerrepo.NewOwnedRun` builds
- Platform
  - Def: layer 0, which hides the operating system
- Program runner
  - Def: the service that runs programs, with timeouts and cleanup
- Python program
  - Def: Python code that Nicely embeds while it moves to Go
- SDK
  - Def: the public Go packages in `sdk/`
- Services
  - Def: layer 2, what providers share while work runs
  - Is not: a service
- Spec ID
  - Def: the name that starts a line of Failures or Acceptance in a `spec.md`
- Test kit
  - Def: `sdk/providertest`, which tests a provider repository
- Worker
  - Def: a user's program that a provider embeds, such as a Bash script
  - Is not: a tool

### Setup

- Catalog
  - Def: one TOML file of translated text for one language
- Homebrew tap
  - Def: `pascalandy/homebrew-tap`, whose formula builds `ncly`
- Local config
  - Def: `config.local.toml`, the overrides of one machine
- Pseudo-locale
  - Def: a test language that marks every catalog string
- Shared config
  - Def: `config.toml`, which can travel between machines
- Tap
  - Def: a Git repository of skills and providers
  - Is not: the Homebrew tap

## Distillation (distill:)

- Candidate
  - Def: a tool of the tool graph that no provider distills yet
- Collection
  - Def: the tools that serve one thing a person holds, such as a video, under a one-word ID
- Distillation
  - Def: turning a tool into a provider with the `nicely-provider` skill
- Error map
  - Def: the table that maps each tool error to one code
- Fact
  - Def: one statement of the intake
  - Values:
    - sourced: a source gives it
    - inference: the author infers it
    - unknown: nobody can give it yet
- Intake
  - Def: the step that records facts and experiments in `intake.toml`
- Job
  - Def: one result that a caller asks of a tool
  - Avoid: tool operation
  - Is not: an operation
- Live test
  - Def: a call to the real tool that proves one job
- Progress record
  - Def: `progress.toml`, one row per job, with its status
  - Avoid: operation index
- Readiness review
  - Def: a review by another session that ends with a verdict
- Tool
  - Def: the external CLI or HTTP API that a provider distills, later an MCP server
  - Avoid: wrapped program
  - Is not: an MCP tool; an AI tool; a worker; a service
- Tool graph
  - Def: the record of each tool that Nicely could distill, with its collections, status, and install, in `docs/tool-graph/`
  - Avoid: tool catalog
  - Is not: a catalog, which holds translated text; a plan or a ranking
  - Why: D079
- Verdict
  - Def: the result of a readiness review
  - Values:
    - Ready
    - Ready with stated limits
    - Needs work
- Wave
  - Def: the jobs that the human chose to verify together

## Runs (run:)

- Artifact
  - Def: a result of an operation, with its path and evidence
- Dry run
  - Def: a simulation that shares preparation with execution and changes nothing outside Nicely's cache
- Effect
  - Def: what an operation does outside Nicely, such as a paid request
- Operation
  - Def: the work that a command prepares and performs
- Pending checks
  - Def: `pending_checks`, what a dry run leaves to execution, such as a key
- Resolved value
  - Def: a value that preparation picked, kept under `resolved`
  - Is not: an input
- Resume
  - Def: an explicit request to continue a recorded run after a check
- Run ID
  - Def: the identifier of one run, given with `--run-id` or generated
- Run record
  - Def: the durable evidence of one operation
  - Is not: a build record
- Step boundary
  - Def: the moment before or after a step change persists

## Agents (agent:)

- Agent
  - Def: an AI program that works through a shell
- Harness
  - Def: the program that an agent runs in: Claude Code, Codex, Pi, OpenCode, or Grok
  - Why: D018 keeps it internal
- Profile
  - Def: a named harness, model, and effort
- Skill
  - Def: a folder with a `SKILL.md` that teaches an agent a task

## Planning (plan:)

### Plan

- Card
  - Def: one pull request of an item
  - Avoid: task
- Decision
  - Def: a record of a choice, why, and what it rejected
- Item
  - Def: one provider or core capability, with an XT or COR ID
  - Avoid: parking lot, for an Idea item
- Milestone
  - Def: one frozen file of `docs/milestones/`
- Principle
  - Def: a rule that shapes every design choice
- Queue
  - Def: the ordered Planned, Ready, and Active items
- Stack
  - Def: pull requests that build on each other
- State
  - Def: an item's frontmatter sentences, from its status on
- Status
  - Def: the first word of state

### Acceptance

- Fixture
  - Def: real, read-only data that a UAT runs on
- Human escalation
  - Def: a case where a UAT agent calls a human
- Preflight
  - Def: `just preflight`, which reads a UAT host
- QA north star
  - Def: the two axes of every UAT: Automation and Economy
- Test as code
  - Def: a check that an agent runs without a human
- UAT
  - Def: user acceptance testing: a human accepts a delivery on a real host
  - Is not: verify-nicely
- UAT protocol
  - Def: the steps that every UAT repeats
- Verification level
  - Def: one step of the verification pyramid
