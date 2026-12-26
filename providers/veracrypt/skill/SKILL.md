---
name: veracrypt
description: Create an encrypted container file with a password, make a keyfile, and check that the ciphers of VeraCrypt work on this machine.
---

# veracrypt

VeraCrypt 1.26.31 or newer is required. It is free, works offline, and needs no account.
On macOS, the installer puts no `veracrypt` on the `PATH`. The user links `/Applications/VeraCrypt.app/Contents/MacOS/VeraCrypt` under that name.

## Choose a command

- Use `ncly veracrypt volume create` for a new encrypted container, which is one file of a fixed size
- Use `ncly veracrypt keyfile create` for a random file that the user will need in addition to a password
- Use `ncly veracrypt test` when the user doubts the installation, or before the first volume on a machine

No command here opens, mounts, or formats a volume, changes a password, or uses a keyfile. Those need the VeraCrypt app or root rights.

## Create a volume

- The password goes in a file, never on the command line. Ask the user for the path, and never print or read the file yourself
- A lost password means lost data. Tell the user to save it first. VeraCrypt advises 20 characters or more
- The new volume has no file system. The user formats it the first time that they mount it
- The size never changes later, and the headers take 256 KiB of it. The disk needs twice that size while the command runs
- Keep the defaults, AES and SHA-512, unless the user asks for others. A volume with `argon2id` opens only in a VeraCrypt that knows it
- The commands never replace a file. For `VERACRYPT_OUTPUT_EXISTS`, choose another name with the user, and never delete the old file yourself

## Use a keyfile

- The user adds the keyfile to a volume in the VeraCrypt app. A volume from this provider starts with a password only
- A lost or changed keyfile locks its volume for good. Tell the user to keep a copy away from the volume
