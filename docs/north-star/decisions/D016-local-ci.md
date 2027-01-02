---
status: accepted
---

# D016 Run checks locally and on GitHub, and release by hand

## Context

Local checks are faster, and `just signoff` proves the exact commit that reaches `main`.

## Decision

Decided 2026-10-05. Changed 2026-10-29 by [#373](https://github.com/pascalandy/nicely/issues/373), and confirmed by Pascal in [#381](https://github.com/pascalandy/nicely/issues/381). Changed 2026-10-30 by [#413](https://github.com/pascalandy/nicely/issues/413). Changed by Pascal on 2026-12-24: GitHub reuses the proof of a commit, and splits the full tier into jobs. Checks run through `just`, Lefthook, and `just signoff`, whose `signoff` status the ruleset of `main` requires. GitHub Actions runs `just check` again for each pull request, and `just check-full` for each push to `main`. The ruleset does not require that check. `just merge` does: it waits for the check of the pull request, and refuses a red one. External pull requests go through the maintainer's agent and `just signoff`. A release runs only when an agent starts the release workflow.

## Reuse the proof of a commit

GitHub runs no check again for a commit that an earlier run proved in the needed tier:

- A push to `main` needs the full tier, on the base `main`. The fast-forward merge keeps the SHA of the pull request, so its full run covers that commit
- An edit of the text or of a label of a pull request needs any tier, on the same base branch. With `epic-close`, it needs the full tier
- Every other event runs the checks, such as a new commit, a new base, or a change of the `epic-close` label

A green check never says which tier it ran. The workflow therefore ends with a step that names the tier and the base, such as `Proved full on main`.
[check-proof.sh](../../../scripts/check-proof.sh) reads that step, and accepts only a positive proof.
These answers prove nothing: a run in the affected tier for `main`, a run of a fork, a later red run, and an API error. The checks then run.
The step names the base branch, not its commit. After a force push of a parent branch, a text edit of the child keeps the older proof.
This reuse never replaces `just signoff`, which repeats its checks on each call.

## Split the full tier into jobs

The job `plan` chooses the jobs. Then `affected` runs the affected tier, or one job per part runs the full tier.
[check.sh](../../../scripts/check.sh) owns the parts, and a check that names no part belongs to `code`.
The job `check` comes last and always runs. GitHub counts a skipped job as green, so [check-verdict.sh](../../../scripts/check-verdict.sh) compares each result with the plan.
A job that failed, was cancelled, or was skipped without a reason of the plan makes `check` red.
Each job starts on its own runner, so the parts share no load. Locally, `just check-full` runs them in order.

## Sign off a commit

`just signoff` uses `sdk/extensionrepo` in core and extension repositories.
The program freezes the full HEAD SHA and creates a detached scratch worktree at that SHA.
It resolves the repository and runs each check in an owned host run, as [Owned runs](../../reference/contract/owned-runs.md) defines.
That run drops `JUST_*`, `GIT_*`, and the Nicely settings of the caller.
It replaces caller `GOFLAGS` with a blank value, which also masks a `GOFLAGS` that `go env -w` keeps. Overlays and module flags can replace committed source or dependencies.
It disables `GOWORK`, which can select external workspace modules.
Other persisted Go settings, such as `GOPRIVATE`, stay.
It runs that worktree's `just check` once, including its dependencies.
In an extension repository, it runs `just finish` first, so it signs no commit before the loop of the skill is done.
A failed check, a changed HEAD, or a changed tracked file prevents signoff.
Uncommitted changes in the caller cannot fix the checked commit.
After the checks pass, `gh signoff --commit <sha>` signs only the frozen SHA.
Success prints `Signed off on <sha>` with the full SHA.

Each run prints the path of its JSON receipt under Nicely's cache folder, in `signoff/`.
That folder must be outside the repository.
The receipt records the SHA, host OS, tool versions, and each invoked gate's exit code.
The gates are `just check`, and `just finish` before it in an extension repository.
The receipt exists before signoff and then records the exit code of `gh signoff`.
The run also keeps its check log, including failures.
The scratch worktree goes when the program returns.
After SIGKILL, run `git worktree remove --force <receipt-folder>/worktree` from the caller, using the printed receipt's folder.
Every run repeats the checks, even when a receipt already exists.

**Rejected.** Local checks alone, because a skipped hook then leaves a broken `main` unseen, as #373 found. GitHub Actions as the only gate, because Pascal often hits its limits, and local checks are faster. A required `check` status, because `signoff` already gates `main`. A proof from the conclusion of the check alone, because an affected run and a full run are both green.

## Consequences

A push can skip the pre-push hook of Lefthook, so a second run on a clean runner shows a broken `main`. Nicely is public, so standard GitHub runners run that check for free.
