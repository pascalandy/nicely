---
id: COR-106
core: "looks and themes"
state: "Planned. COR-106-T1 waits on Pascal's pick from the published mockup nicely-look-themes"
---

# COR-106 looks and themes

## Demo

A human picks a look and a theme in the config, and an agent still gets the same plain text and JSON.

## Scope

[D080](../north-star/decisions/D080-looks-and-themes.md) records the decisions of Pascal and the starting design of this item.
Today `ncly` has one look, `quiet`, and no key changes it.
This item adds the keys `look` and `theme`, the look `rich`, and the themes that Pascal picks.
`quiet` keeps its output byte for byte, so each existing scenario still passes.

A look styles the screens that `sdk/tui` styles today, such as the help page, the error block, and the report of `ncly doctor`.
A provider that renders through `sdk/tui` gets the same look.
A pipe and `--json` get the plain text of `quiet` in every look and theme.

[Help by intent](COR-604-help-intent.md), the [launcher](COR-603-launcher.md), and [ncly config](COR-610-config-command.md) stay ideas.

## Open questions

Pascal settles each question from the published mockup `nicely-look-themes`, in COR-106-T1.

- Which look is the default, `quiet` or `rich`?
- Which theme is the default? The starting design proposes `terminal`.
- Does `fancy` ship? If not, COR-106-T5 moves to Later.
- Which themes ship first, and which themes of T3 Code give color values that Nicely can reuse?

## Cards

| Card | Title | Owner | Depends on | Status |
|---|---|---|---|---|
| COR-106-T1 | Pick the looks and themes | Pascal | — | todo |
| COR-106-T2 | Config keys and their reference | agent | — | todo |
| COR-106-T3 | The rich look | agent | COR-106-T1, COR-106-T2 | todo |
| COR-106-T4 | Themes with fixed colors | agent | COR-106-T1, COR-106-T3 | todo |
| COR-106-T5 | The fancy look | agent | COR-106-T1, COR-106-T3 | todo |

### COR-106-T1 Pick the looks and themes

Pascal picks from the published mockup `nicely-look-themes`: the default look, the default theme, whether `fancy` ships, and the first themes.
An agent then records the pick in D080 and in this item, deletes Open questions, and sets this card to done.

### COR-106-T2 Config keys and their reference

- **Read:** [Configuration](../north-star/contract/configuration.md), [Programs that ncly runs](../north-star/contract/programs-that-ncly-runs.md), [ncly describe](../north-star/core-spec.md#ncly-describe), [D080](../north-star/decisions/D080-looks-and-themes.md)
- **Proves:** `testdata/script/look_config.txtar`, and a test that fails when the reference differs from the declaration

Add the top-level keys `look` and `theme` to core, with the precedence of Configuration.
In this card, `look` accepts only `quiet` and `theme` accepts only `terminal`, so no output changes.
Declare each key of core once in `sdk/config`, with its type, default, values, and description.
Generate the reference of core's keys from that declaration, and link it from Configuration.
The spec answers three questions first:

- What does an unknown value do, so that an older `ncly` still reads a config for a newer one?
- Which variable sets each key, and how does a provider get its value, as `NCLY_LANG` carries the language?
- Does `ncly describe` report the two keys, as it reports `lang`?

### COR-106-T3 The rich look

- **Read:** [D080](../north-star/decisions/D080-looks-and-themes.md), [D060](../north-star/decisions/D060-style-the-plain-text.md), [Output](../north-star/contract/output.md), [sdk/tui](../../sdk/tui/tui.go)
- **Proves:** `testdata/script/look_rich.txtar`

`look = "rich"` styles the screens of Scope with color and weight, and no border, as Pascal picked.
The theme gives the four colors of D080: accent, heading, name, and muted.
`terminal` maps them to ANSI colors, and the status colors do not change.
Under `CLICOLOR_FORCE=1`, the scenario shows the styles of `rich`, and the text of `quiet` once the styles are removed.
If Pascal picked `rich` as the default, this card makes it the default.
Point the comment of the styles in `sdk/tui/tui.go` to D080.

### COR-106-T4 Themes with fixed colors

- **Read:** [D080](../north-star/decisions/D080-looks-and-themes.md), [D060](../north-star/decisions/D060-style-the-plain-text.md), [Output](../north-star/contract/output.md), [Configuration](../north-star/contract/configuration.md)
- **Proves:** `testdata/script/look_themes.txtar`, and a contrast test that covers every theme

Change Output first, because it allows only the 16 ANSI colors today.
Add the key `appearance`, `dark` or `light`, and the themes that Pascal picked.
Each theme is one table of the four colors for each appearance.
Huh v2.0.3, which `sdk/tui` uses for forms, already ships the Charm, Dracula, and Catppuccin themes for each appearance.
The spec says what a theme with fixed colors does without `appearance`, and on a terminal with fewer colors.
`ncly` decides from the environment only, and never queries the terminal.
A test checks the contrast of each color against the background of each appearance, so a new theme adds one table.
Credit the source of each palette, and check that its license allows the reuse.

### COR-106-T5 The fancy look

- **Read:** [D080](../north-star/decisions/D080-looks-and-themes.md), [D060](../north-star/decisions/D060-style-the-plain-text.md), [Output](../north-star/contract/output.md)
- **Proves:** `testdata/script/look_fancy.txtar`

This card stays only if Pascal picks `fancy` in COR-106-T1.
Otherwise, the pull request that records the pick moves it to Later.
`fancy` is `rich` with frames, tables, and tree lines.
Its frames change the text, so this card revises D060 and Output first.
Each frame reflows at each width of the terminal and in each language, such as the longer text of French.
A pipe and `--json` still get the plain text of `quiet`.

## Later

### User theme files

A user defines a theme in a file of the config folder, with the four colors for each appearance.

Revisit condition: A user asks for a theme that Nicely does not ship.

### More themes

The themes of D080 that do not ship first, such as more themes of T3 Code.
Each costs one table and passes the contrast check.

Revisit condition: Pascal asks for one.

### Reference of provider keys

A manifest declares the type, default, and description of each config key, so the generator documents the table of a provider too.
Today the spec of each provider documents its table, as Configuration says.

Revisit condition: A provider adds a config key that its spec does not document.
