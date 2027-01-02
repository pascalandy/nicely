# Provider identity

This part defines a provider's identity and command ownership, as [D064](../../north-star/decisions/D064-shared-domains.md) decides.

## Identity and root

A manifest declares `domain` and an optional `name`.
Each part matches `[a-z][a-z0-9]*`.
An absent `name` identifies a whole-domain provider.
A present `name` is nonempty and names one job in that domain.
The domain names a family of work, such as `video`.
Neither part names the wrapped tool.

The provider slug is `domain` when `name` is absent, or `<domain>-<name>` when present.
The executable name after `ncly-` must equal the slug declared by the manifest.
The provider root is the command path `domain` or `<domain> <name>`, respectively.
The slug is the provider root's words joined by `-`.
The two-part limit applies to identity, not to command paths beneath the root.
Thus `ncly-video-color-grade` is invalid, while an existing path such as `transcript run youtube` remains valid.

For example, `domain = "video"` and `name = "convert"` identify `video-convert`.
Its executable is `ncly-video-convert`.
Its root command can take an argument, as `ncly video convert clip.mov` does.
A later `video-subtitle` provider owns `ncly video subtitle ...` independently.

A provider declares its root and only commands beneath that root.
A named provider never declares the domain root.
Every parent beneath its provider root is also declared.
A provider adds commands and never replaces a command, under [principle 13](../../north-star/3-principles.md#13-providers-add-never-change) and [D044](../../north-star/decisions/D044-additive-extensions.md).

## Identity uses

The slug identifies the provider wherever the domain previously identified one provider.
Command paths still use separate words.
Existing whole-domain identities and stored data remain unchanged.

| Use | Form for `video-convert` |
|---|---|
| Executable and its Go entry directory | `ncly-video-convert`, `cmd/ncly-video-convert/` |
| Exported sidecars | `ncly-video-convert.toml`, `ncly-video-convert.locales/`, `ncly-video-convert.skill/` |
| Skill frontmatter and lookup | `name: video-convert`, `ncly skill view video-convert` |
| Catalog IDs | `video-convert.` prefix, such as `video-convert.summary` |
| Own errors and warnings | Uppercase slug with hyphens replaced by underscores, then `_`, such as `VIDEO_CONVERT_FAILED` |
| Config table and declared keys | `[video-convert]`, `video-convert.preset` |
| Status command | Provider root followed by `status`, such as `ncly video convert status` |
| Doctor component and check IDs | `video-convert`, `video-convert.<check>` |
| Doctor discovery check | `extensions.video-convert`, with the existing JSON key `domain` holding `video-convert` |
| Auth grant and revoke argument | One slug word, as `ncly auth grant <service> video-convert` |
| Grant storage and auth JSON | Existing `domain` key holds `video-convert`, including status, answers, and dry-run plans |

The legacy JSON key `domain` remains a provider identity field in doctor and auth.
It does not become a family selector.
[Grants](grants.md) defines grant binding.
[Configuration](configuration.md) defines config ownership and uninstalled tables.

The optional manifest `name` preserves `format_version = 1` and `contract_version = 1`.
An older host skips a two-part executable name under its existing discovery rule.
Named providers require the Nicely release that implements this part.

## Shared domain group

Core supplies the domain group for selected named providers, even when only one exists.
The group lists their valid roots in alphabetical order in help, completion, and describe.
Core adds one catalog entry for the group's translated summary that takes the domain word.
The group has no handler, provider skill, requirements, or supported execution modes.
Its describe entry has `source: "core"` and no `skill` key.
A provider root keeps its own summary and source.
That root's describe entry carries `skill`, under [ncly describe](../core-spec.md#ncly-describe).
The bundled `skill` provider identifies that skill by the provider slug.

`ncly video` and `ncly video --help` print the domain group's help without starting any provider.
`ncly describe video` returns the group and the selected providers' commands.
[ncly doctor](../core-spec.md#ncly-doctor) defines component selection.
The same slug rule applies to auth and doctor completion.

Different roots never overlap, so core attaches each provider's declared subtree beneath the group.
Core needs no merge of declarations at individual command paths.
[Discovery](discovery.md) defines selection and conflicts.
[Dispatch](dispatch.md) defines execution.
