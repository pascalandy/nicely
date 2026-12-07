---
id: COR-638
core: "one dry-run answer shape"
state: "Idea from an audit on dca6b5c2. Revisit when a new contract version is planned"
---

# COR-638 one dry-run answer shape

Every command that supports `--dry-run` would answer with `dry_run`, set to `true`.
Each item of `pending_checks` would be an object with `id` and `message`.

Today, [Dry-run answer](../north-star/contract/dry-run-answer.md) gives this shape to recorded operations only.
[Publication declaration](../north-star/contract/publication.md) lets an item be a string or an object.
So a caller tests the type of each item before it reads one.

With `ncly-image-shrink v0.1.0`, `ncly image shrink one.png --dry-run --json` answers without `dry_run`.
Its `pending_checks` is `["output.smaller","publication.link"]`.
On `dca6b5c2`, `ncly transcript run youtube --url <url> --dry-run --json` answers `"dry_run":true`, and each of its items has `id` and `message`.

`ncly describe` reports the same `pending_checks` split in the declared schemas.
`image shrink` and `video convert`, from `ncly-video-convert v0.2.0`, declare strings.
Only `image shrink` omits `dry_run` there.
`transcript run youtube`, `agent run`, and `auth grant` declare objects.

A string that becomes an object changes a type.
That is a breaking change under [Compatibility](../north-star/contract/compatibility.md), so it needs a new contract version and a decision.
`image shrink` and `video convert` live in their own repositories, so each one needs its own change.
