---
name: wireguard
description: Make the keys of a WireGuard VPN, such as a private key for a new peer, the public key of a private key, and a preshared key between two peers.
---

# wireguard

`wg` 1.0.20260223 or newer is required. It is free, works offline, and needs no account. It ships in the package `wireguard-tools`.

## Choose a command

- Use `ncly wireguard genkey` for the private key of a new machine. Each machine gets its own
- Use `ncly wireguard pubkey` for the public key that the other peers need. It reads the file of the private key
- Use `ncly wireguard genpsk` for an optional secret that two peers share. Make one for each pair of peers

These commands never read or change a WireGuard interface, and never write a configuration.

## Keep the keys private

- Each key goes to a new file that only the user can read. The answer gives its path, never the key
- Never open or print the file of a private or a preshared key. Give its path to the user
- A public key is no secret. Read its file when the user needs the text
- An existing file is never replaced. Choose a new name, and never delete an old key without the consent of the user

## Read the answer

- `clamped` false means that the input of `pubkey` was probably not made by `genkey`. wg takes any key of the right length, so it can be a public or a preshared key. Ask the user before you use the result
- `clamped` true is no proof, because 1 random key in 32 passes too
- `WIREGUARD_OUTPUT_NOT_PRIVATE` means that the folder would show the key to other users. Choose another folder
