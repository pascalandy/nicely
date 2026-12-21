# Add an official provider

How do you propose or distill a tool as an official Nicely provider?

An official provider gives `ncly` the commands of one tool, such as a CLI or an HTTP API.
It lives in `providers/<name>/` of this repository, builds with `just install`, and serves every user.
[D083](north-star/decisions/D083-official-and-custom-providers.md) separates it from a custom provider, which only its user keeps.

## The prompt

In a Nicely checkout, ask your agent to use [`distill-a-provider`](../.agents/skills/distill-a-provider/SKILL.md).
Give it the same request you would paste below. Replace the example tool and jobs with yours.

```text
Build an official Nicely provider. Read AGENTS.md in the Nicely checkout first.
If I lack a checkout, ask me where to clone it first.
Follow the eight steps in providers/skill/nicely-provider/SKILL.md with my exact request.
For a new attempt, use a separate worktree on a fresh branch from origin/main.
Stop on a collision. Resume only the named attempt when I explicitly request a restart.
Deny every external action unless I grant that specific action and scope.

Tool: ImageMagick (magick)
Jobs: Convert a JPEG image to WebP
```

## Choose the scope

Name the results you want in your own words. Use `Jobs: all` to select every eligible job.
For a clear new request, an [independent coordinator](north-star/contract/distillation-request.md) can verify the proposal without asking you for a hash.
Without a coordinator or an independently approved digest, the author stops with the proposal before development.
Both entries use the same [request and status](north-star/contract/distillation-status.md#equivalent-requests).
An ambiguous name or request needs clarification before any write.
A new attempt stops if the provider already exists.
Ask explicitly to extend an existing provider or refresh its upstream version.
Each gets a separate attempt. A restart keeps its selection, grants, evidence, and review count.

## Grant only what you need

Omit `Consent` to keep all four [permissions](north-star/contract/distillation-attempts.md#independent-grants) denied.
To allow only temporary dependencies, append this line to either request.

```text
Consent: install dependencies without sudo in the attempt workspace
```

For a free production read without a sandbox, name the approved service and scope separately.
Production writes and paid calls without a sandbox stay blocked.
Permanent installation needs its own destination.
Publication needs its own destination and permission to push or open a pull request.

## Check the work at each step

Use the [eight steps](../providers/skill/nicely-provider/SKILL.md) in order.
Keep notes outside the checkout, in the private workspace. Record each command and result in the [author's checklist](../providers/skill/nicely-provider/rules.md#the-checklist).

| Step | Evidence to inspect |
|---|---|
| 1. Access | The tool identity, disposable target and explicit grants |
| 2. Contract | Saved sources for the tool version, supported inputs, results and errors |
| 3. Selection | The saved [status](north-star/contract/distillation-status.md#status-response) matches the request, approved jobs and grants |
| 4. Client | A safe probe or its documented limit, plus tests for known and unknown errors |
| 5. Commands | [Offline tests](../providers/skill/nicely-provider/rules.md#tests) cover each refusal and exit, even with the program absent |
| 6. Live tests | A passing `just check`, then [receipts](north-star/contract/distillation-live.md) and cleanup for the approved jobs on the pinned revision |
| 7. Review | An [independent reviewer](../providers/skill/nicely-provider/review.md) approves that same revision |
| 8. Verdict | `finish` returns `ready` and exit 0 for the complete selection |

If the coordinator already initialized this attempt, check its status at step 3 before coding.
After a code change, repeat the affected checks and obtain new receipts and approval for the new revision.

## Distillation commands

Both the prompt and [`distill-a-provider`](../.agents/skills/distill-a-provider/SKILL.md) drive the same offline and live recipes in a Nicely checkout:

- [`just distill init`](north-star/contract/distillation-attempts.md#start-or-restart-an-attempt): prepare an isolated workspace for an approved selection
- [`just distill status`](north-star/contract/distillation-status.md#status-response): inspect the next unfinished check without running the provider
- `just distill check <tool|--all>`: validate saved distillation records offline
- [`just distill live`](north-star/contract/distillation-live.md): prove each approved job against the installed tool in that workspace
- [`just distill review`](north-star/contract/distillation-verdict.md#review-events): check independent approval for the current commit
- [`just distill finish`](north-star/contract/distillation-verdict.md#final-result): verify all selected jobs and compute the final verdict without publishing

The agent builds in isolation and prepares registrations in the candidate before independent review.
It reports verified jobs, exclusions, obstacles, and any action you must take.
A [ready verdict](north-star/contract/distillation-verdict.md#final-result) alone triggers no delivery.
For a standalone provider in your own repository, use `ncly skill view nicely-providers` and the Copier template.
