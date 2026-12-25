# Look terms

This part of the [taxonomy](../01-taxonomy.md#core-core) holds the Look family of the core context.

- Appearance
  - Def: the key `appearance`, `dark` or `light`, which tells a theme with fixed colors the background of the terminal
  - Avoid: dark mode; color mode
  - Is not: interactive mode; the theme of the terminal
  - Why: D080. `ncly` never queries the terminal for its background
- Look
  - Def: how much structure and decoration a screen of `ncly` has, under a name such as `quiet`, `rich`, or `fancy`, which the key `look` selects
  - Avoid: skin; display mode
  - Is not: a theme; a style, which is the weight and the color of one word
  - Why: D080
- Theme
  - Def: the four colors of a screen, for accent, heading, name, and muted, under a name such as `terminal`, which the key `theme` selects
  - Avoid: palette; color scheme
  - Is not: the theme of the terminal, which the `terminal` theme follows; a status color, such as the red of `fail`
  - Why: D080
