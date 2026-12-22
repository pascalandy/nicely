# Nicely glossary

The vocabulary, model, actors, facts, and rules of Nicely's domain, in five rungs.
Each rung uses only the rungs below it.

## Rungs

- [01-taxonomy.md](01-taxonomy.md): what does this word mean here?
  - [publication.md](01-taxonomy/publication.md) holds the Publication family of core, to keep the rung within its size limit
  - [look.md](01-taxonomy/look.md) holds the Look family of core, for the same reason
  - [providers.md](01-taxonomy/providers.md) holds the official and custom kinds of provider, for the same reason
  - [secrets.md](01-taxonomy/secrets.md) holds the Secrets family of core, for the same reason
  - [distillation.md](01-taxonomy/distillation.md) holds the terms of the Distillation context, for the same reason
- [02-ontology.md](02-ontology.md): how do these terms relate?
  - [distillation.md](02-ontology/distillation.md) holds the Distillation context, to keep the rung within its size limit
- [03-actors.md](03-actors.md): who acts in the domain?
- [04-knowledge-graph.md](04-knowledge-graph.md): what is true?
- [05-guardrails.md](05-guardrails.md): what is refused or required, and what checks it?

Generic design words, such as layer, interface, and API, live in [Design vocabulary](../architecture/design-vocabulary.md).
This glossary does not redefine them.

## Contexts

- Core `core:`, core: providers, commands, the contract, keys, and the host
- Distillation `distill:`, core: tools, the tool graph, and how the `nicely-provider` skill turns a tool into a provider
- Runs `run:`, supporting: operations, run records, and resume
- Agents `agent:`, supporting: agents, harnesses, profiles, and skills
- Planning `plan:`, generic: items, cards, decisions, and acceptance
- Distillation → Core, customer-supplier: a `distill:Tool` becomes a `core:Provider`, and each `distill:Job` in scope becomes a `core:Command`
- Core → Runs, customer-supplier: a `core:Command` performs a `run:Operation` through `sdk/record`
- Agents → Core, conformist: an `agent:Agent` calls each `core:Command` through the agent contract
- Planning → Core, separate-ways: a `plan:Decision` explains a rule of the contract through a link

## Prefixes

```turtle
@prefix core: <urn:nicely:core:> .
@prefix distill: <urn:nicely:distill:> .
@prefix run: <urn:nicely:run:> .
@prefix agent: <urn:nicely:agent:> .
@prefix plan: <urn:nicely:plan:> .
@prefix ex: <urn:nicely:example:> .
@prefix foaf: <http://xmlns.com/foaf/0.1/> .
```

## Conventions

- `Avoid`: words that name this concept elsewhere. Translate them as you read, and never write them
- `Is not`: a nearby concept that a reader can confuse with this one
- `Why`: the reason for a terminology decision. Do not undo it without that reason
- `tk`: an ambiguity that an agent left. `0o0o`: a flag that a human left
- In each section, terms follow alphabetical order
- A decision ID, such as D070, names a file of [decisions/](../decisions/README.md)
- Wire names, such as `EXTENSION_INVALID`, say extension where this glossary says provider, until contract version 2 of D076
- Name a doc by its file, such as `contract.md`, `core-spec.md`, or a provider's `spec.md`, never the guide, cli-spec, or the spec alone

## Find

- Everything about a term: `rg -ni "provider" docs/north-star/glossary`
- An Id, in the glossary and the rest of the project: `rg -nw "ProgressRecord"`
- An actor: `rg -n "^- Reviewer" docs/north-star/glossary/03-actors.md`
- Open ambiguities: `rg -n "^\s+- tk " docs/north-star/glossary`

## Add

- Bottom up, in one change: term (01), relation (02), actor (03), then facts (04) and guardrail (05)
- A renamed term: the old word becomes an `Avoid`, and each rung follows
- With the domain-ontology skill, run its verifier after each addition
