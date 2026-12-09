---
name: nicely-auth
description: Use when an ncly command needs a key, or answers AUTH_MISSING, KEYRING_UNAVAILABLE, KEY_NOT_GRANTED, or TERMINAL_REQUIRED.
---

# Nicely keys and grants

A key stays with the human. You find where each key comes from, and relay what the human must do.

- List the keys that installed providers need, and where each one comes from, with `ncly auth status --json`. Its findings are under `services`, and it never prints a key
- On `AUTH_MISSING`, `KEYRING_UNAVAILABLE`, `KEY_NOT_GRANTED`, or `TERMINAL_REQUIRED`, relay `hint` and `next` to the human. The human stores the key with `ncly auth login` and grants it to a provider with `ncly auth grant`, or takes a grant back with `ncly auth revoke`. Never type or pipe a key yourself, and never grant one
- On `CREDIT_EXHAUSTED`, the account of a service has not enough credit for the call. Ask the human to choose: add credit as the hint says, or use the free tool that the provider's skill names, when it names one
- Auth grant and revoke select one provider with its slug, as doctor does: `ncly auth grant SERVICE SLUG`
- `ncly doctor` warns `GRANT_UNUSED` for a grant whose provider is gone from its path, or no longer declares the service. Relay its `next` to the human
