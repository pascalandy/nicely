---
name: units
description: Convert measurements, reduce expressions, find compatible units, list definitions, locate the GNU Units database and check or trace its definitions.
---

# GNU Units

Use GNU Units 2.27 or later. It works offline without an account or payment.
Linux needs the GNU executable named `units`. On macOS, `/usr/bin/units` is BSD Units.
Homebrew's `gnu-units` formula provides `gunits` and an existing `units` alias.
Run `gunits '2 m' cm` directly or use the formula's alias for Nicely:

```sh
PATH="$(brew --prefix gnu-units)/libexec/gnubin:$PATH" ncly units convert '2 m' cm
```

- Use `convert` for quantities, including `tempC(20)` to `tempF` and `2Hz` to `s`. Check `reciprocal` for inverse dimensions. For mixed targets like `ft;in`, read `values` in target order. GNU Units omits trailing zeros. The first component is also in `value`
- Use `reduce` for the definition of a name or the primitive dimensions of an expression
- Use `compatible` to find targets with matching dimensions and `list` to browse all names and definitions
- Use `file` to locate the installed database, `check` to validate it and `trace` to see individual checks and skipped functions

Use `--system gaussian` with `list`, `check` or `trace` to inspect Gaussian definitions. Other choices are `si`, `gauss`, `esu`, `emu`, `hlu`, `natural`, `natural-gauss`, `hartree`, `planck` and `planck-red`.

Only installed definitions apply. Personal settings and history are disabled.
Currency rates come from the installed snapshot and may be stale.
