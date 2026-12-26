# Password, encryption, and privacy providers

Which password, encryption, and privacy providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `age` | external | `age`, `age-plugin-batchpass` | none | none | Encrypt and decrypt files with age keys, SSH keys, or a passphrase | Distilled; verified with `just distill verify` |
| `oathtool` | external | `oathtool` | none | none | Generate and check HOTP and TOTP one-time passwords from a key file | Distilled; verified with `just distill verify` |
