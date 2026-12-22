# Secret terms

This part of the [taxonomy](../01-taxonomy.md#core-core) holds the Secrets family of the core context.

- Encryption tool
  - Def: a cryptographic program, such as `age` or `gnupg`, that encrypts and decrypts a vault or file without managing credentials
  - Is not: a vault; a secret broker
- Key source
  - Def: where core reads a granted key at runtime, from the environment first or from the OS keychain
  - Values:
    - env: `<SERVICE>_API_KEY` in the process environment, such as from `fnox exec`
    - keychain: Nicely's entry in the OS keychain, stored by `ncly auth login`
  - Is not: a grant; a vault
  - Why: D010 keeps key lookup in `env` and `keychain`, and `ncly auth status` reports `source`
- Master credential
  - Def: the human-held root key, passphrase, or factor that unlocks a vault, never stored inside it or given to an agent
  - Is not: a key; a secret stored inside a vault
- Password manager
  - Def: a human-facing tool, such as `1Password CLI` or `bitwarden-cli`, that stores, generates, and retrieves credentials in a vault
  - Is not: the OS keychain
  - Note: one tool can act as both a password manager and a secret broker, as `1Password CLI` does with `op run`
- Secret
  - Def: a sensitive value kept confidential by a human, such as a password, token, API key, or two-factor seed
  - Note: a key is a secret for one service under `ncly auth`
- Secret broker
  - Def: a tool, such as `fnox`, that resolves secrets from vaults and injects them into a command environment without plaintext files
  - Avoid: secret store; secret manager
  - Is not: a vault; the OS keychain
  - Note: a password manager can also act as a secret broker when it injects secrets into a command environment
- Vault
  - Def: an encrypted container that stores secrets at rest, such as an age-encrypted `fnox` config, a `.kdbx` file, or the OS keychain
  - Avoid: password vault, as a catch-all for the whole secret stack
  - Is not: a password manager; a secret broker; an encryption tool
