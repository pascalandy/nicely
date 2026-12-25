# Manage keys and grants

**English** · [Français (Canada)](../translations/fr-CA/cles-et-acces.md) · [Español](../translations/es-419/claves-y-accesos.md)

How do you store API keys, inject them from a secret broker, and grant them to providers?

Nicely keeps keys with the human operator.
Keys live in the OS keychain or in `<SERVICE>_API_KEY` environment variables, never in config files or flags.
Core passes a key to a provider only after a human explicitly grants that provider access.

## Store a key in the keychain

Run `ncly auth login` with the service name:

```bash
ncly auth login deepgram
```

In a terminal, Nicely asks `[y/N]` before it replaces an existing key, then reads the new key in a masked field.
To read a key from a file or pipe without echoing it, pass `--stdin`:

```bash
ncly auth login deepgram --stdin < /path/to/key
```

Remove a stored key with `ncly auth logout <service>`.

## Use environment variables or a secret broker

Export `<SERVICE>_API_KEY`, such as `DEEPGRAM_API_KEY`, to override the OS keychain.
This works over SSH and on headless Linux machines without a desktop keyring.
With `fnox`, run a command without persisting secrets on disk:

```bash
fnox exec --only DEEPGRAM_API_KEY --if-missing error -- \
  ncly transcript run youtube --url "https://www.youtube.com/watch?v=VIDEO_ID"
```

Grants still apply when a key comes from an environment variable.

## Grant and revoke provider access

Grant a service key to one installed provider in a terminal:

```bash
ncly auth grant deepgram transcript
```

Each grant requires a typed `[y/N]` confirmation in a terminal.
Grants bind to the exact executable path where `ncly` found the provider.
Another binary with the same name earlier in `PATH` inherits no grant and fails with `KEY_NOT_GRANTED` when the invocation needs that key.
Run `ncly auth grant` in a terminal to replace the grant; that prompt shows both the previous and new paths.
A Homebrew upgrade behind the same symlink keeps its grant.

Take a grant back at any time:

```bash
ncly auth revoke deepgram transcript
```

## Inspect key and grant status

Check every declared key, its source, and its granted providers without printing secret values:

```bash
ncly auth status
ncly doctor
```

If a command lacks access, it returns one of three structured error codes:

- `KEY_NOT_GRANTED`: no human granted that service to that provider path (a command run skips key lookup without a grant)
- `AUTH_MISSING`: neither the environment variable nor the OS keychain holds the key
- `KEYRING_UNAVAILABLE`: the OS keychain could not be reached

A provider may mark a key optional in its manifest.
`ncly describe <command> --json` shows required and optional keys for each command.
