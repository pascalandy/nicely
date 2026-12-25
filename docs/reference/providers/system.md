# System providers

Which system providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `fastfetch` | external | `fastfetch` | none | none | Show the hardware and software facts of this computer, and draw them as a text report with a logo | Distilled; verified with `just distill verify` |
| `glances` | external | `glances` | none | none | Read and save the CPU, memory, disk, network, sensor, and process statistics of this machine | Distilled; verified with `just distill verify` |
