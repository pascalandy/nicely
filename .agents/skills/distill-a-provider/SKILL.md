---
name: distill-a-provider
description: Use to create, resume, extend or refresh an official Nicely provider in this repository.
---

# Distill an official provider

Use the [official prompt](../../../docs/official-provider.md#the-prompt) with the user's exact `Tool` and `Jobs`.
Read the [eight steps](../../../providers/skill/nicely-provider/SKILL.md) in this worktree. Replace the example.
For a clear new request, prepare the proposal before asking for anything. Follow step 3 for the independent match.
If the coordinator just initialized the attempt, run `just distill status <tool> --workspace <dir>`.
Confirm the request, selection and grants at step 3. Continue from the next unfinished check without repeating initialization.
Do not ask the human to calculate a digest. Never supply missing consent or infer permission from a request to build.
Pass only explicit grants and targets. Keep working notes and check results in the private workspace. Commit only the requested provider, its records and registrations.
Keep any explicit mode and attempt ID. Follow the prompt's checkout rules and stop at the same verdict.
