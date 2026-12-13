---
name: distill-a-provider
description: Use when asked to distill a CLI or HTTP API into a new official Nicely provider.
---

# Distill an official provider

Follow the [official provider prompt](../../../docs/official-provider.md#the-prompt) with the user's tool and requested jobs.
Include only permissions the user granted in `Consent`. Omit that line if the user gave none.
If the user did not ask for a pull request, report the result of step 8 and stop before pushing.
