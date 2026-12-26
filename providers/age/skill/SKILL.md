---
name: age
description: Encrypt a file for one or more people with their age or SSH public keys, protect a file with a passphrase, or decrypt an .age file.
---

# age

age 1.4.0 or newer is required, with the plugin `age-plugin-batchpass` of the same package for a passphrase. It is free, works offline, and needs no account.

## Choose a command

- Use `ncly age encrypt` to send a file to people whose public keys you have, or to lock it with the user's own key file
- Use `ncly age decrypt` for a file that a key opens
- Use `ncly age passphrase encrypt` only when the reader has no key. A key is stronger than a passphrase that a person can remember
- Use `ncly age passphrase decrypt` for a file that a passphrase opens
- When you do not know which one opens a file, try a dry run. `AGE_PASSPHRASE_REQUIRED` and `AGE_IDENTITY_REQUIRED` name the other command

These commands make no keys. A user without one runs `age-keygen -o key.txt`, which prints the public key to share.

## Keep secrets private

- A secret key and a passphrase stay in files. Ask the user for the path, and never print or read such a file yourself
- Only a public key goes on the command line. It starts with `age1`, `ssh-ed25519`, or `ssh-rsa`
- Encrypt only for keys that the user confirms. Each recipient can open the whole file, and nobody can take that back
- Losing the key or the passphrase loses the content. Before the user deletes an original, decrypt the new file once to check it
- The input always stays, so the clear file is still on the disk after an encryption

## Read the answer

- `recipients` counts the keys that open the file. Compare it with the number of readers. The same key given twice counts twice
- `skipped_recipients` above 0 means that a recipients file holds SSH keys that age ignores. Tell the user, because their owners cannot open the file
- `post_quantum` is false when a future quantum computer could open the file, as with classic `age1` keys and all SSH keys. Keys that start with `age1pq1` avoid that
- A dry run of a decryption opens the whole file and writes nothing, so it proves the key and the file
- A dry run of an encryption checks the keys, and does not read the content

## Limits

- One call handles one file. Pack a folder first, such as with `ncly ouch compress`
- An empty file can be encrypted, but its decryption answers `AGE_EMPTY_OUTPUT` and writes nothing
- A key that needs a plugin works when that plugin is installed and asks nothing. The plugin is a separate program, so Nicely does not check what it does
- A decrypted file is readable as the umask allows. Choose a private folder for a secret
