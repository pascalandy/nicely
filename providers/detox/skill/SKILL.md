---
name: detox
description: Clean awkward filenames, preview a file rename, transform a list of names, or discover Detox sequences and filters.
---

# Detox

Detox 3.0.1 runs locally without an account, key, payment or network.

- Use `ncly detox list` for available sequences and `ncly detox inspect` to see their filters and settings. Use a trusted rules file when the system has no sequences
- Use `ncly detox clean` for a text file with one filename per line. Use nonempty UTF-8 lines of at most 255 bytes and a file of at most 1 MiB. It returns names without touching the files
- Use `ncly detox rename` for one regular file. Preview with `--dry-run` first. Existing destinations are always refused. For bulk substitutions use `ncly rename preview`
