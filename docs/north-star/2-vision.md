---
status: draft
---

# Nicely vision

What should someone be able to do with Nicely, even on a new machine?

## Destination

A person says, "Use Nicely to convert my video." They do not need to know which tool can do it.
Their agent finds a suitable command, checks what it needs, and asks before installing a missing program.
The person can inspect the proposed output, decide whether to replace a file, and use the result.
[D073](decisions/D073-providers-in-the-repository.md) gives this test for the project.

### What Nicely is

Nicely is a curated CLI toolbox that humans and AI agents operate equally well. Its command is `ncly`.
Pascal builds it for his own work first and publishes it for anyone.
Nicely runs on macOS and Linux. Omarchy, which is based on Arch, is the reference Linux. Windows is not a target.
The [business case](1-business-case.md) separates current capabilities from plans, including [D085](decisions/D085-logging-and-telemetry.md).
Current builds send no telemetry.

### Agents in both directions

Any agent with a shell can use Nicely, so `ncly` never needs to know which agent calls it.
A person can also use Nicely to give an agent a trusted task.
A provider that needs another provider uses the same CLI as the agent.
[Commands and skills](../reference/commands.md#agents-in-both-directions) explains how agents discover commands and recover work.

## Signs of success

- A person can reuse the command printed after a form without entering the same values again
- An agent can use a newly installed provider without a new integration. It finds the provider's skill and checks the planned effects before it acts
- When a key is missing, the person can grant access without giving the key to the agent
- After a lost answer, the next session can verify a saved transcript or identify an uncertain charge. While the run record exists, it never has to guess whether to pay again
- A provider author can make a tool available to people, agents, and other providers without editing core
