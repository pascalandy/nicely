---
name: gnuplot
description: Plot a function of x as a text chart from an expression or a local gnuplot script, optionally with a numeric argument.
---

# gnuplot

Use `plot` to inspect a curve such as `sin(x)` directly in a terminal.
Use `script` for a file containing one line such as `plot x**2`.
Use `call` to vary a numeric parameter in a file such as `plot x+ARG1`.

The read-only subset accepts x, decimal numbers, parentheses, +, -, *, /,
**, sin, cos, tan, exp, log, sqrt and abs. Only call accepts ARG1.
Scripts cannot change settings, read other files or execute shell commands.
The chart uses 79 columns and 25 rows. The mark count includes the legend.
