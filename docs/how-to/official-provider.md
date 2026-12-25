# Add an official provider

How do you distill a tool as an official Nicely provider?

An official provider gives `ncly` the commands of one tool, such as a CLI or an HTTP API.
It lives in `providers/<name>/` of this repository, builds with `just install`, and serves every user.
[D083](../explanation/decisions/D083-official-and-custom-providers.md) separates it from a custom provider, which only its user keeps.

## The prompt

In a Nicely checkout, ask your agent to use [`distill-a-provider`](../../.agents/skills/distill-a-provider/SKILL.md).
Give it your tool name and desired scope (`Jobs: all` is the default).

```text
Use .agents/skills/distill-a-provider/SKILL.md to build an official Nicely provider.
Read AGENTS.md first and work in a separate worktree on a fresh branch from origin/main.
Deny external actions unless I grant them explicitly.

Tool: zstd
Jobs: all
```

## Choose the scope

Use `Jobs: all` to select every eligible job, or describe a narrower set of results in your own words.
An ambiguous tool name or scope needs clarification before any write.
A new attempt stops if the provider already exists.
Ask explicitly to extend an existing provider or refresh its upstream version.
Each gets a separate attempt. A restart keeps its selection, grants, and evidence.

## Grant only what you need

Omit `Consent` to keep all four [permissions](../reference/contract/distillation-attempts.md#independent-grants) denied.
To allow temporary dependencies inside the attempt workspace, append this line.

```text
Consent: install dependencies without sudo in the attempt workspace
```

For a free production read without a sandbox, name the approved service and scope separately.
Production writes and paid calls without a sandbox stay blocked.
Permanent installation and publication require separate explicit grants after verification passes.

## Check the work at each step

Follow [`.agents/skills/distill-a-provider/SKILL.md`](../../.agents/skills/distill-a-provider/SKILL.md) in order.
Keep notes outside the checkout, in the private workspace. Record commands in the [author's checklist](../../.agents/skills/distill-a-provider/rules.md#the-checklist).

| Step | Evidence to inspect |
|---|---|
| 1. Access | The tool identity, disposable target, and explicit grants |
| 2. Contract | Saved sources for the tool version, inputs, results, and errors |
| 3. Selection | `just distill status` matches the request, frozen jobs, and grants |
| 4. Client | Typed client using `sdk/wrap` and `sdk/platform`, plus error mapping tests |
| 5. Commands | [Offline tests](../../.agents/skills/distill-a-provider/rules.md#tests) pass with and without the program on `PATH` |
| 6. Verification | `just check` passes offline, then `just distill verify` returns `ready: true` |
| 7. Report | Final counts, exclusions, blockers, and any user-chosen review via [review.md](../../.agents/skills/distill-a-provider/review.md) |

## Distillation commands

[`distill-a-provider`](../../.agents/skills/distill-a-provider/SKILL.md) drives three technical commands in a Nicely checkout:

- [`just distill start`](../reference/contract/distillation-attempts.md#start-or-restart-an-attempt): initialize or resume an isolated attempt workspace (`--jobs all` by default)
- [`just distill status`](../reference/contract/distillation-status.md#status-response): inspect current progress and the next unfinished step without modifying files
- [`just distill verify`](../reference/contract/distillation-verdict.md#final-result): compile the provider in isolation, run real-tool assertions, verify cleanup and registrations, and return `ready` (add `--offline` for fast record checks)

Nicely never orchestrates models, review rounds, or pull requests.
The user or agent harness decides when to review, which models to run, and when to publish.
For a standalone provider in your own repository, use `ncly skill view nicely-providers` and the Copier template.
