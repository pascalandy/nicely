---
name: fastfetch
description: Show the facts of this computer, such as its processor, graphics card, memory, disks, battery, screen, system version, and uptime, and draw them as a text report with a logo.
---

# fastfetch

`fastfetch` 2.72.0 or newer is required. It needs no account, key, or payment.

- Use `ncly fastfetch show` for facts as data. Name only the modules that you need, because the default report covers the whole computer
- Use `ncly fastfetch modules list` to find the name of a module
- Use `ncly fastfetch render` when a human wants to see the report, with a logo or without one
- Use `ncly fastfetch watch` to see how a value moves, such as `memory` or `cpuusage`. It ends after its last frame
- Use `ncly fastfetch logos list` and `ncly fastfetch logos show` to find and see a built-in logo
- Use `ncly fastfetch config create` for a config file that a human can edit. `ncly fastfetch structure` and `ncly fastfetch presets list` show what a report can start from
- Use `ncly fastfetch paths config`, `ncly fastfetch paths data`, and `ncly fastfetch features list` when fastfetch misses a file or a device

The facts name this computer: its users, host, addresses, networks, serial numbers, and the song that plays. Ask before you share them.
A fact with `detected` false carries the reason, such as a missing battery. `render` and `watch` name these modules in `missing`, as the report names them, because the text leaves them out. A report with no fact and no drawing fails.
`run --text` writes the reason of a missing module in its text, and does not fail for it.
`shell` and `terminal` describe the program that started the command, so an agent gets its own.

A config can start programs. `show`, `render`, and `watch` refuse such a config. Run `ncly fastfetch run` with `--dry-run` first, read its programs, and run it only when the user trusts them. They can change any file. A `lua:` format counts as a program, because it can load another file. fastfetch hides the exit of a program, so read its text to see whether it worked.
No command loads the config of the user on its own. Name it with `--config`.

An image logo prints codes that only a terminal with the same image protocol can draw. `--logo-type chafa` draws it with colored characters, for any terminal, and needs the packages `chafa` and `imagemagick`. A config takes no image logo. The provider does not offer the public address or the weather.
