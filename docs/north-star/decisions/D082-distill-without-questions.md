---
status: accepted
---

# D082 Distill a tool without questions to the human

## Context

A provider serves every end user, so its first wave is each job in scope, unless the human names fewer.
Each run stopped at another place.
One run of Codex stopped at step 1 to ask for the test target, and one of Opus wrote its client with two workarounds.
Two runs of DeepSeek wrote no client, then reported steps 1 to 3 as done.
Step 2 ended on "no handler sends a request", which holds while no handler exists.
On a Mac without `qpdf` or `yq`, each install was one more question.
In the QA of this change, two runs met the cap of 10,000 bytes on a manifest.
One exempted the manifest in `tools/`, and the other changed `scripts/install.sh`.

## Decision

Decided 2026-12-08. Pascal chose it after six runs of the `nicely-provider` skill by three model families.
Revised 2026-12-09 by [D083](D083-official-and-custom-providers.md), which moves the prompt to `docs/official-provider.md` and limits rule 6 to official providers.

1. The prompt of "Distill a tool into a provider" in `README.md` holds the answers of the human. Its `Jobs` line names the first wave, and `all` is its default
2. Its `Consent` line lets the agent install a missing program without sudo. It also lets the agent test the read-only jobs of a service without a sandbox, within its published limits
3. The agent asks no question while a step can continue. Its one final message names each action that only the human can take, such as a key grant
4. The client moves from step 2 to step 4, with the error map, and covers the jobs of the wave
5. Before the agent ticks a step, it runs the check of its "Done when" and quotes the result
6. The tool graph and the `use-nicely` skill name each distilled tool
7. `just limits` skips the manifest of a provider, because the host reads it whole. The agent never changes a check, its limits, or a decision record

**Rejected.** A first wave that the agent chooses, which breaks the rule that the human chooses each wave.
One question about the wave after the inventory, which stops each run once.

## Consequences

**Revises.** [D081](D081-distillation-first-runs.md), whose third rule asked for the agreement of the human during the run.
