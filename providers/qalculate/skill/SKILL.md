---
name: qalculate
description: Calculate an expression, convert units, currencies, dates, and time zones, solve an equation, integrate or factor, show a number in binary, octal, or hexadecimal, write a result as LaTeX, run a file of calculations, and look up functions, units, and physical constants.
---

# qalculate

qalc 5.13.1 or newer is required. It is free and needs no account. It ships in the package `libqalculate`.

## Choose a command

- Use `ncly qalculate calculate` for one expression. Units, dates, equations, and calculus use the same command
- End an expression with `to` and a unit or a form, such as `'5 ft to cm'`, `'52 to factors'`, or `'1978 to roman'`
- Use `ncly qalculate bases` for a number in binary, octal, decimal, and hexadecimal
- Use `ncly qalculate latex` to paste a result in a LaTeX document
- Use `ncly qalculate run` for several lines that share variables, functions, settings, or a stack
- Use `ncly qalculate search` to find a name, and `ncly qalculate info` to read its arguments, value, or relation
- Use `ncly qalculate functions`, `units`, `variables`, or `prefixes` to list one kind of name

Quote each expression, because a shell reads `*`, `(`, and `$` itself.

## Read the answer

- `result` is the text of the answer. `number` is present only for a plain number
- `approximate` is true when the result was rounded. Use an exact approximation to keep fractions and roots
- `reading` shows how qalc read the expression. Compare it with your intent, because qalc reads an unknown word as a product of units
- Write a decimal with a point and no thousands separator. qalc reads `3,14 * 2` as the two values 3 and 28
- `QALCULATE_NOTICE` carries a warning of qalc, such as an ignored operator. The result can then answer another question

## Know the limits

- A currency result uses saved rates and never opens the network. `QALCULATE_OLD_RATES` gives their age. The user runs `qalc -e` to download new rates
- `command`, `export`, and `plot` are refused, because they start a program or write a file
- `load(table.csv)` reads a local CSV file. The path is relative to the current folder
- Saved variables, functions, and settings of the user are never read or changed. Define them in the file for `run`
- In `bases`, `^` is an exclusive or, and a negative binary number is in two's complement
- In `run`, a decimal keeps its form. A file that names `exact` or `fraction` gets fractions, such as `24 + 243/500`
- `run` stops at the first line that fails, and then gives no result
