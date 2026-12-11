---
id: COR-106
core: "looks and themes"
state: "Parked. Tracked in plan/waves/W28-looks-and-themes.md; COR-106-T1 waits on Pascal's pick from nicely-look-themes"
---

# COR-106 looks and themes

## Demo

A human picks a look and a theme in the config, and an agent still gets the same plain text and JSON.

## Scope

[D080](../north-star/decisions/D080-looks-and-themes.md) records the decisions of Pascal and the starting design of this item.
Today `ncly` has one look, `quiet`, and no key changes it.
This item adds the keys `look` and `theme`, the look `rich`, and the themes that Pascal picks.
`quiet` with the `terminal` theme keeps the output of today byte for byte, so each existing scenario still passes.
The card that builds the default that Pascal picked, a look or a theme, makes it the default.

A look styles the help page, the error block, and the reports, such as `ncly doctor` and `ncly run list`.
Forms and prompts keep the structure that [Modes](../north-star/contract/modes.md) gives them.
A provider gets a look on the screens that it renders through an SDK that has it.
A stream that gets no style today gets the same bytes in every look and theme.
That covers a pipe without `CLICOLOR_FORCE`, `--no-color`, and each JSON answer.
An answer that reports the two keys, such as `ncly describe`, differs only in their values and their sources.

[Help by intent](COR-604-help-intent.md), the [launcher](COR-603-launcher.md), and [ncly config](COR-610-config-command.md) stay ideas.

## Cards

| Card | Title | Owner | Depends on | Status |
|---|---|---|---|---|
| COR-106-T1 | Pick the looks and themes | Pascal | — | todo |
| COR-106-T2 | Config keys and their reference | agent | — | todo |
| COR-106-T3 | The rich look | agent | COR-106-T1, COR-106-T2 | todo |
| COR-106-T4 | Themes with fixed colors | agent | COR-106-T1, COR-106-T3 | todo |
| COR-106-T5 | The fancy look | agent | COR-106-T1, COR-106-T3 | todo |

### COR-106-T1 Pick the looks and themes

Pascal settles four questions from the published mockup `nicely-look-themes`:

- Which look is the default: `quiet`, `rich`, or `fancy`?
- Which theme is the default? The starting design proposes `terminal`.
- Does `fancy` ship? If not, COR-106-T5 moves to Later.
- Which themes ship first?

An agent then records the pick in D080 and in this item, and sets this card to done.

### COR-106-T2 Config keys and their reference

- **Read:** [Configuration](../north-star/contract/configuration.md), [Programs that ncly runs](../north-star/contract/programs-that-ncly-runs.md), [ncly describe](../north-star/core-spec.md#ncly-describe), [D080](../north-star/decisions/D080-looks-and-themes.md)
- **Proves:** `testdata/script/look_config.txtar`, and a test that fails when the reference differs from the declaration

Add the top-level keys `look` and `theme` to core, with the precedence of Configuration.
In this card, `look` accepts only `quiet` and `theme` accepts only `terminal`, so no screen changes.
Declare each key of core once in `sdk/config`, with its type, default, values, and description.
Generate the reference of core's keys from that declaration, and link it from Configuration.
The spec answers three questions first:

- What does an unknown value do, so that an older `ncly` still reads a config for a newer one?
- Which variable sets each key, and how does a provider get its value, as `NCLY_LANG` carries the language?
- Does `ncly describe` report the two keys, as it reports `lang`? That adds two entries to its `config` array, with their resolved values.

### COR-106-T3 The rich look

- **Read:** [D080](../north-star/decisions/D080-looks-and-themes.md), [D060](../north-star/decisions/D060-style-the-plain-text.md), [Output](../north-star/contract/output.md), [sdk/tui](../../sdk/tui/tui.go)
- **Proves:** `testdata/script/look_rich.txtar`

`look = "rich"` styles the screens of Scope with color and weight, and no border, as D080 defines it.
The theme gives the four colors of D080: accent, heading, name, and muted.
`terminal` maps them to ANSI colors, and the status colors do not change.
Under `CLICOLOR_FORCE=1`, the scenario shows the styles of `rich`.
Without `CLICOLOR_FORCE`, it shows that a pipe and a JSON answer give the same bytes under `rich` as under `quiet`.
If `rich` changes only color and weight, its text without the styles equals the text of `quiet`, as D060 asks.
If `rich` keeps a label or a mark from the mockup, revise D060 and Output first, as D080 says.
Point the comment of the styles in `sdk/tui/tui.go` to D080.

### COR-106-T4 Themes with fixed colors

- **Read:** [D080](../north-star/decisions/D080-looks-and-themes.md), [D060](../north-star/decisions/D060-style-the-plain-text.md), [Output](../north-star/contract/output.md), [Configuration](../north-star/contract/configuration.md), [Modes](../north-star/contract/modes.md)
- **Proves:** `testdata/script/look_themes.txtar`, and a contrast test that covers every theme with fixed colors

Change Output first, because it allows only the 16 ANSI colors today.
Add the key `appearance`, `dark` or `light`, and the themes that Pascal picked.
Each theme is one table of the four colors for each appearance.
Huh v2.0.3, which `sdk/tui` uses for forms, ships Charm, Dracula, and Catppuccin themes.
They are a source of colors, and its Dracula theme has the same colors for both appearances.
The spec says what a theme with fixed colors does without `appearance`, and on a terminal with fewer colors.
Forms keep the colors that Modes gives them.
A theme recolors them only after Pascal picks that from a mockup, and this card then revises Modes first.
`ncly` never queries the terminal for its colors or its background.
A test checks the contrast of each fixed color against a reference background for each appearance.
So a new theme adds one table.
Credit the source of each palette, and check that its license allows the reuse.

### COR-106-T5 The fancy look

- **Read:** [D080](../north-star/decisions/D080-looks-and-themes.md), [D060](../north-star/decisions/D060-style-the-plain-text.md), [Output](../north-star/contract/output.md)
- **Proves:** `testdata/script/look_fancy.txtar`

This card stays only if Pascal picks `fancy` in COR-106-T1.
Otherwise, the pull request that records the pick moves it to Later.
`fancy` is `rich` with frames, tables, and tree lines.
Its frames change the text, so this card revises D060 and Output first.
Each frame reflows at each width of the terminal and in each language, such as the longer text of French.
A stream that gets no style today still gets the same bytes.

## Later

### More themes

The themes of D080 that do not ship first, such as more themes of T3 Code.
Each costs one table and passes the contrast check.

Revisit condition: Pascal asks for one.

### Reference of provider keys

The generated reference covers the keys of core.
The spec of each provider documents its table, as Configuration says.

Revisit condition: Pascal asks for one reference of every key.
