---
name: gnuplot
description: Plot a function of x as a text chart from an expression or a local gnuplot script, optionally with a numeric argument.
---

# gnuplot

Use `plot` to inspect a curve such as `sin(x)` directly in a terminal.
Use `script` for a file containing one line such as `plot x**2`.
Use `call` to vary a numeric parameter in a file such as `plot sin(ARG1*x)`.
For negative values or filenames starting with a dash, put flags before
`--`, as in `ncly gnuplot call --json -- -curve.gp -3`.

Use x, decimal numbers (including 1e2), parentheses, +, -, *, /, **,
sin, cos, tan, exp, log, sqrt and abs. Put a signed operand after an
operator in parentheses, as in `x+(-1)`. Only call accepts and requires
ARG1 (up to 32 characters). Expressions allow up to 512 bytes.
Scripts allow up to 1024 bytes and one plot command with a space or tab
before the expression. Scripts cannot change settings, read other files
or execute shell commands.

The 79-column, 25-row chart has no legend. Marks count plotted stars.
Compare chart_crc32 (IEEE CRC-32 of the chart text) to detect changes
even when two curves have the same number of marks.
