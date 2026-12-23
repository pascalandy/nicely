# D080 Let the config select a look and a theme for humans

Decided 2026-12-07 by Pascal.
A human who runs `ncly` in a terminal gets a crafted look, and the config selects it.
An agent gets the same plain text and JSON in every look.
[COR-106](../../../plan/waves/W28-looks-and-themes.md) plans the work.

1. The look of `ncly` is configuration. Shipped defaults apply, and the config of the user overrides them, with the precedence of [Configuration](../contract/configuration.md)
2. Two keys select what a human sees. `look` is how much structure and decoration a screen has. `theme` is which colors it uses
3. A look has a name. The working set is `quiet`, `rich`, and `fancy`
4. Pascal chose `terminal`, `charm`, `dracula`, and `catppuccin` as the themes to start with. The themes of T3 Code, an app for coding agents, join them where Nicely can reuse their color values. COR-106-T1 confirms which of them ship first
5. A human in a terminal gets the look. An agent asks for JSON with `--json` or `NCLY_JSON=1`, and gets no look. JSON stays off by default, so a human needs no flag. Nicely adds nothing for an agent that forgets the variable
6. The look work comes before Canadian French, so COR-106 comes before [COR-102](../../../plan/waves/W29-i18n.md) in the queue. Decision `D012` of [the plan](../../../plan/decisions.md) reversed this order on 2026-12-23. [Principle 7](../principles.md) covers several languages, not French alone, and does not change
7. Each option of the configuration has clear reference documentation

## The looks

`quiet` is the output of today.
Its help and errors are variant D of the M00-T4 mockups, which Pascal picked on 2026-10-06.
Variant D joins the quiet help of variant A and the errors of variant B, which lead with their code.
Its forms and reports are the picks of [M07](../../milestones/M07-forms.md).
No numbered decision recorded the pick of variant D.
The comment of the styles in `sdk/tui/tui.go` and [PR #17](https://github.com/pascalandy/nicely/pull/17), with its commit fa1d991f, held it.

`rich` adds color and weight to `quiet`, and draws no border.
`fancy` is `rich` with frames, tables, and tree lines.

## Starting design

These points come from the plan of COR-106.
Pascal read them and refused none, but they are not his decisions.
The card that builds each point confirms it or changes it.

- `terminal` is the proposed default theme. It uses the 16 ANSI colors, which follow the theme of the terminal, as D060 chose
- A theme changes four colors only: accent, heading, name, and muted
- The status colors of pass, warn, fail, and hint stay the ANSI colors of the terminal in every theme. A word or a mark always carries the meaning
- A theme with fixed colors needs the key `appearance`, `dark` or `light`, because `ncly` never queries the terminal for its background
- A stream that gets no style today gets the same bytes in every look and theme: a pipe without `CLICOLOR_FORCE`, `--no-color`, and each JSON answer. An answer that reports the two keys differs only in their values and their sources
- `fancy` costs the most. Its frames must reflow at each width and in each language, and they contradict D060. Nicely builds it last, if at all
- A generator writes the reference of the keys from their declaration, so the two cannot differ
- A contrast check runs for every theme with fixed colors, so a new theme costs one table

## How it fits other decisions

[D060](D060-style-the-plain-text.md) stays the rule of the `terminal` theme, for `quiet` and for `rich`.
`rich` follows D060 while it changes only the weight and the color of the text that a pipe gets.
The mockup also gives `rich` a label and marks, which change the text.
If Pascal keeps them, COR-106-T3 revises D060 and Output first.
This decision revises D060 for a theme with fixed colors. D060 rejected fixed palettes, because they can fail on a light theme.
Fixed colors apply only when the resolved `theme` is such a theme, whatever source Configuration gives it. The key `appearance` tells that theme whether the background is dark or light.
[Output](../contract/output.md) keeps the 16 ANSI colors until COR-106-T4 changes it.
`fancy` contradicts D060, because its frames change the text.
If Pascal picks `fancy`, its card revises D060 and Output first.

A look stays in `sdk/tui`, with the Charm libraries of [D001](D001-go-cobra-charm.md), and Fang stays rejected.
The keys live in the shared and local config files of [D023](D023-shared-and-local-config.md).
No look adds a button, as [D059](D059-no-buttons.md) decides.

**Why.** Pascal ran `ncly` and found that its help looks like a bare shell script.
The pick of 2026-10-06 was never a numbered decision, and no document asked for a crafted look for humans.
So each later choice of look followed `quiet`, the only reference.
A config lets each human pick a look, and agents keep the same text and JSON.

**Revises.** D060, for a theme with fixed colors.

**Rejected.** A query of the terminal for its background, which Output forbids when `ncly` decides how to style.
JSON by default, which makes each human add a flag.
A guess whether an agent calls `ncly`, because [vision.md](../vision.md) says that `ncly` never needs to know which agent calls it.
One look in code with no config, which keeps a bare help for humans.
