# Password, encryption, and privacy providers

Which password, encryption, and privacy providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `age` | external | `age`, `age-plugin-batchpass` | none | none | Encrypt and decrypt files with age keys, SSH keys, or a passphrase | Distilled; verified with `just distill verify` |
| `clamav` | external | `clamscan` | none | none | Scan local files and folders for malware, inspect a suspicious file, and copy an infected one | Distilled; verified with `just distill verify` |
| `keepassxc` | external | `keepassxc-cli` | none | none | Manage local KeePassXC databases, entries, groups and attachments and generate passwords | Distilled; verified with `just distill verify` |
| `mat2` | external | `mat2`, `exiftool`, `perl` | none | none | Inspect and clean metadata in PNG, CSS and flat ZIP files | ExifTool requires Perl on PATH |
| `oathtool` | external | `oathtool` | none | none | Generate and check HOTP and TOTP one-time passwords from a key file | Distilled; verified with `just distill verify` |
| `openvpn` | external | `openvpn` | none | none | Make OpenVPN keys, and list the ciphers, digests, and curves that OpenVPN can use | Distilled; verified with `just distill verify` |
| `veracrypt` | external | `veracrypt` | none | none | Create encrypted file volumes and keyfiles, and run the self-tests of VeraCrypt | Distilled; verified with `just distill verify` |
| `wireguard` | external | `wg` | none | none | Make WireGuard private, public, and preshared keys in private files | Distilled; verified with `just distill verify` |
