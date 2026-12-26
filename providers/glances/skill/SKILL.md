---
name: glances
description: See how busy this machine is now, its CPU, memory, load, disks, network, temperatures, and running processes, watch a statistic over time, and save such statistics as CSV or JSON.
---

# glances

`glances` 5.0.0 or newer is required. It needs no account, key, or payment. It reads this machine only, never another one.

- Use `ncly glances read` for exact numbers now, such as `cpu mem load`. Read `processlist` to find what uses the CPU or the memory, and `sensors` for temperatures
- Use `ncly glances sample` to watch a few numbers for a moment, such as `cpu.total`. Its values are text, as `glances` prints them
- Use `ncly glances summary` for an overview that a human reads. It also renders a Jinja template
- Use `ncly glances export-csv` to record statistics over time, one row per interval, for a chart or a spreadsheet
- Use `ncly glances export-json` to keep one snapshot in a file
- Use `ncly glances modules` to see which command can use a plugin

A command waits for its refreshes: `read` takes about two intervals, and an export takes `--cycles` times `--interval`. Set a timeout that is long enough.
The first two cycles of a CSV export give no row, so `--cycles 4` gives two or three rows. `complete` is false when a later cycle gave no row.
A CSV export saves nothing when a disk or a network interface comes or goes during the run. Choose plugins such as `cpu`, `mem`, and `load` for a long one.

Read `without_data` before you conclude. It names the plugins that found nothing, such as `raid` on a machine without an array. In `read`, `complete` is false when a plugin failed, and `failed` names it.

The provider ignores the `glances.conf` of the user, so nothing in it runs or reaches the network. For the same reason, it does not offer the plugins that need that file, such as `ports` and `folders`.
A process list holds full command lines, which can hold secrets. Ask before you share it.
To see the space of each filesystem, `ncly duf` gives more detail.
