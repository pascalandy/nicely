---
name: openvpn
description: Make the keys of an OpenVPN server and its clients, such as a tls-crypt key, a tls-crypt-v2 server or client key, or an auth-token key, and list the ciphers, digests, TLS ciphers, and elliptic curves that OpenVPN can use on this machine.
---

# openvpn

openvpn 2.7.10 or newer is required. It is free, and these commands work offline without root rights and without an account.
They never open a tunnel, and they read no VPN profile.

## Choose a key

- Use `ncly openvpn server-key generate`, then `ncly openvpn client-key generate` once per device, for a new server. Each device gets its own key (`tls-crypt-v2`)
- Use `ncly openvpn shared-key generate` when the server and all clients share one key (`tls-crypt` or `tls-auth`)
- Use `ncly openvpn token-key generate` for the key of `--auth-gen-token-secret`, so that login tokens stay valid after a restart of the server

These keys protect the control channel or the tokens. They replace no certificate and no private key of a PKI.

## Keep the keys private

- The answer gives the path of the key, never the key. Do not print or read the file yourself
- Only its owner can read a new key file. Send a key to its device over a channel that is already safe, such as `scp`
- The server key and the token key stay on the server
- `OPENVPN_OUTPUT_NOT_PRIVATE` means that the folder would show the key to other users. Choose another folder
- An existing file is never replaced. Before you suggest to delete an old key, tell the user that each device that uses it loses its access
- The metadata of a client key is encrypted in the key, but it shows in the list of processes while the command runs. Put a device name there, never a password

## Choose an algorithm

- `ncly openvpn cipher list` gives the names for `--data-ciphers`. Never suggest one with `deprecated` or `disabled`. `tls_only` means that the cipher does not work with a static key
- `ncly openvpn digest list` gives the names for `--auth`. A digest of 0 bits reports no fixed size
- `ncly openvpn tls-cipher list` gives the names for `--tls-ciphersuites` (`tls13`) and `--tls-cipher` (`tls12`), the most preferred first
- `ncly openvpn group list` gives the names for `--ecdh-curve` and `--tls-groups`. openvpn leaves out X25519 and X448 there

A list shows what this machine offers. The other side of the tunnel must support the same algorithm.
