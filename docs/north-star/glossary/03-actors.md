# Actors

## Core (core:)

- Core
  - Role: finds the providers, checks each call and answer, and starts the provider that owns a command
  - Class: `core:Core`
  - Limit: knows no tool, never changes a valid answer, and replaces a protocol failure with `RUNTIME`
- End user
  - Role: asks an agent for a result in plain words, and says yes or no once before an install
  - Class: `foaf:Person`
  - Limit: never runs `ncly` or a setup step, as D078 decides
- Human
  - Role: logs in each key, grants it to a provider, and answers prompts in a terminal
  - Class: `foaf:Person`
  - Accountability: answers for each key that a provider receives
- Provider
  - Role: runs the commands of one tool or one job, and answers under the contract
  - Class: `core:Provider`
  - Limit: adds commands under its root and never changes another command

## Distillation (distill:)

- Author
  - Role: distills one tool with the `nicely-provider` skill
  - Class: `agent:Agent`
  - Responsibilities:
    - record the intake
    - keep the progress record and the error map
    - mark each row of the chosen wave `tested`, with a passing live test, or `blocked`, with its exact error
- Reviewer
  - Role: runs the readiness review and records its verdict
  - Class: `agent:Agent`
  - Limit: works in a recorded session that differs from each author's, as D069 decides
- Tool
  - Role: answers the live tests, and is the authority on what it does
  - Class: `distill:Tool`
  - Limit: a distillation never changes it

## Agents (agent:)

- Agent
  - Role: calls `ncly` through a shell, and acts on `code`, `next`, and the exit code
  - Class: `agent:Agent`
  - Limit: never logs in or grants a key, and relays that hint to the human

## Planning (plan:)

- Owner
  - Role: decides the principles and the decisions, does the cards that the owner column gives to Pascal, and accepts each UAT
  - Class: `foaf:Person`
  - Members:
    - Pascal
