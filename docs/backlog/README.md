# Backlog

This folder holds shipped 1xx history, parked items, and 6xx ideas.
Active planning moved to [plan/01-project.md](../../plan/01-project.md) under Rolling Wave Planning.
[D065](../north-star/decisions/D065-backlog-items.md) owns IDs, number bands, and release versions.
[D042](../north-star/decisions/D042-milestones-and-cards.md) keeps each item to one capability and each card one pull request.

## Queue

## Plan rules

Active planning lives in [plan/01-project.md](../../plan/01-project.md) under Rolling Wave Planning.
This folder keeps shipped 1xx history, parked items, and 6xx ideas.
GitHub milestones are retired from planning rules.
The queue lists Planned, Ready, and Active items when any exist.
`just next` serves the first queued item, or points to `plan/01-project.md` when the queue is empty.
`just status` reads the frontmatter and prints the provider and core tables.
Parked items and ideas wait outside this queue.
Process work stays in issues and gets no item ID.

## Format

Each file is named `<ID>-<1 to 3 lowercase keywords>.md`.
Its frontmatter holds exactly three keys, in this order: `id`, `provider` or `core`, then `state`.
The first word of `state` is its status.
The rest carries versions, repositories, Epics, frozen history, Next, Later, or a revisit condition.
Quote values that contain `#`, and keep frontmatter free of comments and backslashes.

```yaml
---
id: XT-102
provider: transcript
state: "Ready. Next card is the dry-run lock fix. Shipped by M13 and M16"
---
```

Planning an idea now adds a wave to [plan/01-project.md](../../plan/01-project.md) instead of assigning a 1xx ID.
Only an item without done cards can be renumbered.

A 1xx item's body uses Demo, optional Scope, Open questions, Cards, optional After, and Later.
An idea says what it would do, and its state gives its revisit condition.
Later keeps deferred source text and its conditions.
Deferred options are not MVP acceptance criteria.
Select one small useful slice before planning an idea.
[D061](../north-star/decisions/D061-smallest-useful-capability.md) records the scope audit of PR #156.
The 16 files in [milestones](../milestones/README.md) are frozen history and are only link-checked.
Create no new M file.

## Statuses

| Status | Meaning |
|---|---|
| Idea | A 6xx item, with no cards, outside the queue |
| Parked | Chosen 1xx work outside the queue, with no card started; questions and todo cards may remain |
| Planned | In the queue, with no done card; holds open questions or todo cards |
| Ready | In the queue, without open questions; has at least one todo card and none done |
| Active | In the queue, with done and todo cards and no open questions |
| Shipped | Has no todo card or open questions |

A provider maintained in its own repository, such as XT-101, keeps its cards in that repository's Epic.
The exceptions are COR-103 and COR-104, which hold the verification cards of video-convert.
XT-107 is also an exception: its cards prove the template on a new provider, so they stay here.
A pull request here sets each of them to done, as [Cards](#cards) says.

## Make an item ready

Legacy procedure for queued backlog items. New planning adds a wave in [plan/01-project.md](../../plan/01-project.md).

When `just next` names a Planned item with open questions, make it ready.
[dev-preferences.md](../north-star/dev-preferences.md#merge-after-an-independent-review) says how many pull requests this takes.

1. Settle each open question in the named spec, then delete Open questions.
   Ask Pascal only what is his to decide, such as a look, a cost, or a principle.
2. Finish the cards and trace each through the [code map](../north-star/architecture.md#code-map).
   Name the package and check that it may reach what the card needs.
   Reach a forbidden import through the CLI after the item that adds its command.
   Give an item the cards that its feature needs, each proving one capability in one pull request.
   Each card links what to read and names its scenarios.
   A decision that only Pascal can make is a card owned by Pascal.
   Cards waiting for that decision depend on it.
   A Pascal check that blocks no card belongs under After.
3. Keep Demo to one sentence that the cards prove together.
4. Set the first word of state to Ready when the sections that the cards read are written.
   `just next` then prints the first card when this item reaches the front of the queue.

After a plan pull request merges, fix stale item and card references in each open issue labeled `4-epic`.
List the updated issues in that pull request.

## Cards

Cards have IDs such as `XT-102-T1`.
The table columns are Card, Title, Owner, Depends on, and Status.
Each card has one `### <card> <title>` section.
An agent card starts with Read links and a Proves line.
Work that matters is a card, so item files hold no checkboxes.

Each code span in Proves is a path from the repository root.
Name commands, such as just check, without code spans.
For a done card, `just test` checks that each path exists.

The card's pull request sets its table status to done.
For a card done in another repository, a pull request here sets it to done and links that pull request.
With done and todo cards, the item becomes Active.
With no todo card, it becomes Shipped and leaves the queue.
`just test` rejects any other combination.

## Release a shipped item

[D065](../north-star/decisions/D065-backlog-items.md) owns release versions.
[D043](../north-star/decisions/D043-milestone-versions.md) owns the release triggers, and
[release-nicely](../../.agents/skills/release-nicely/SKILL.md) owns the release procedure.

## Everyday domains

- [Markdown view](XT-103-markdown-view.md)
- [Video convert](XT-101-video-convert.md)
- [Image shrink](XT-107-image-shrink.md)
- [Video and image jobs](XT-602-video-image-jobs.md)

## Other deferred scope

Parked from M17: exhaustive inventories of two machines, histories and packages, and the rule
that every writing command supports files, folders, globs, batches, progress, records, and
resume. A safe one-file transformation does not inherit all of those capabilities.

Writing commands still need dry run, destination validation, overwrite consent, and truthful retry behavior for their actual effects.
