---
name: gnuplot
description: Plot functions, numeric tables and 3D surfaces, fit models, summarize data, load and save bounded scripts and render chart files.
---

# gnuplot

Use `plot` for up to ten functions of x on one chart. Give each curve
as a separate argument. Use `script` for up to ten ordered files, one
chart each. Definitions persist across files. Use `load` to replay one
file and `save` to write its checked definitions and plot without session
settings. Use `call` for one file with one to nine decimal arguments,
such as `plot ARG1*x+ARG2`. Use each argument. Put flags before `--`
for a negative value, as in `ncly gnuplot call --json -- line.gp -3 1`.

A script has up to 1024 bytes. Put one definition per line before a
final `plot` or `splot`. Define numeric a, b or c and a nonrecursive
function such as `f(x)=a*sin(x)` or `f(x,y)=x*y`. Invoke it as written,
as in `splot f(x,y)`. Commands, shell escapes and file references outside
this grammar are refused.

Expressions allow 512 bytes, pi, parentheses, +, -, *, /, **, sin, cos,
tan, exp, log, sqrt, abs, sgn, real, imag, arg, sinh, cosh, atan, asin and
acos. Put a signed operand after an operator in parentheses, as in
`x+(-1)`. A number has at most 32 characters. Nonzero magnitudes range
from 1e-100 through 1e100. Charts have 25 rows of 79 columns each.
Marks count stars only. Compare chart_crc32 for points and colour maps.

Use `data` with lines, points, boxes, boxplot or histogram for x y rows.
Use errorbars for x y uncertainty. Use heatmap or image for x y value
grids, sorted by increasing y then increasing x with the same x coordinates
in each row. Use `surface grid` for a wireframe or `surface surface` for
a function of x and y. Separate columns with whitespace. Supply 2 to 1024
rows in at most 32768 bytes. Use `stats` for the second column.

Use `fit` for at least three xy or xyz rows. Supply the model and initial
a and b, as in `ncly gnuplot fit curve.dat xy 'a*b**x' 1.5 1.8`.
For xyz, use x and y as predictors. Inspect converged and wssr (weighted
sum of squared residuals). A false converged flag means the returned parameters
are provisional. The iterative fit stops after 100 iterations. For an
exact xy line with model a*x+b, gnuplot can solve the regression directly
and verify zero residual on every row. Models must return real values,
use both parameters and depend on a predictor that varies across rows.

Use `render` with a terminal, source kind, input and output. Choose
function, surface, script or any data style including grid.
Try `ncly gnuplot render svg function 'sin(x)' wave.svg --dry-run`.
Preview save and render before writing. Use --force for replacement.
If the destination changes during an authorized write, inspect it before
retrying after GNUPLOT_OUTPUT_CONFLICT.
PNG and PDF terminal names include png, pngcairo and pdfcairo.
The epslatex and cairolatex terminals produce ZIP archives with plot.tex
and its companion. Printer and display streams go to files only.
No viewer opens. The lua driver uses tikz and caca exports ANSI.

Supported terminals
- block caca cairolatex canvas cgm context domterm dpu414 dumb dxf emf
- epscairo epslatex epson_180dpi epson_60dpi epson_lx800 fig gif hp500c hpdj
- hpgl hpljii hppj jpeg kittycairo kittygd lua nec_cp6 okidata pbm pcl5
- pdfcairo pict2e png pngcairo postscript pslatex pstex pstricks sixelgd
- sixeltek starc svg tandy_60dpi tek40xx tek410x texdraw tikz tkcanvas vttek
- webp xlib xterm
