# D070 Handle SIGHUP as SIGTERM

Decided 2026-12-05 by the lead of the hardening work, as a default that Pascal can reverse. [Cancellation](../contract/programs-that-ncly-runs/cancellation.md) holds the rule.
`ncly` and the SDK handle SIGHUP as SIGTERM: they send SIGTERM to the programs, answer `TERMINATED`, and exit 143.
A SIGHUP that a process inherits as ignored, as under `nohup`, stays ignored.

**Why.** A closing terminal sends SIGHUP. Before this decision, `ncly` then exited 129 with nothing on stdout or stderr.
The extension, its workers, and its private staging stayed behind.
The SIGTERM path adds no error code and no exit code, so it is the smallest change to the contract.
A program that the extension starts gets SIGTERM, which it already handles under the contract.
Go's `signal.Notify` removes an inherited ignore, so the listener checks `signal.Ignored` first, and `nohup` keeps its effect.

**Rejected.** Ignoring SIGHUP, which keeps work running after its terminal closed. A caller that wants this already has `nohup`.
A distinct answer with exit 129. It adds an error code, takes an exit code that the shell keeps, and asks each extension to handle a third signal.
