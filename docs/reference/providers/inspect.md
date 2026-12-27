# Inspect providers

How do you query an installed provider, and which providers live outside this repository?

This page continues [First-party providers](../providers.md).

## Inspect live commands

Do not rely on static command lists. Query the installed provider directly:

```bash
ncly <provider> --help
ncly describe <provider> --json
ncly describe qpdf check --json
ncly doctor <provider> --json
ncly skill view qpdf     # external providers; use `ncly skill view nicely` for bundled skills
```

Check offline distillation records for the one hundred thirty-seven distilled providers with `just distill verify --offline --all`.
Browse candidate tools and verified install chains in the [tool graph](../../tool-graph/README.md).

## Standalone providers outside Nicely

External providers can also live in their own repositories created from this repository's Copier template.
Examples include `ncly-video-convert` and `ncly-image-shrink`.
Named providers share a domain root such as `video convert` while keeping independent slugs for config, doctor checks, and grants.
See [How Nicely works](../../explanation/how-nicely-works.md#provider-template-and-verification) and `ncly skill view nicely-providers` to install or build them.
