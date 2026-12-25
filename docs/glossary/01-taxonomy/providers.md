# Provider kinds

This part of the [taxonomy](../01-taxonomy.md#providers) holds the official and custom kinds of provider, to keep the rung within its size limit.

- Custom provider
  - Def: a provider that its user builds and keeps in `~/.config/nicely/providers/<name>/`, which Nicely reads and never versions
  - Avoid: private provider; local provider; personal provider
  - Is not: a provider repository; a secret, since custom means that the user keeps it
  - Why: D083
- Official provider
  - Def: a first-party provider, as its users see it: it ships with Nicely, and a pull request adds or changes it
  - Avoid: public provider
  - Is not: a custom provider
  - Why: D083
