---
name: oathtool
description: Give the current 2FA code of a secret key, the code of a given time or counter, or several one-time passwords in a row, and check whether a TOTP or HOTP code is valid.
---

# oathtool

oathtool 2.6.15 or newer is required. It is free, works offline, and needs no account. It ships in the package `oath-toolkit`.

## Choose a command

- Use `ncly oathtool totp generate` for the code that an authenticator app shows. This is the usual kind of 2FA
- Use `ncly oathtool totp check` to know whether such a code is valid now or at a given time
- Use `ncly oathtool hotp generate` for a token that follows a counter instead of the time
- Use `ncly oathtool hotp check` to know whether such a code is valid, and which counter to save next

## Keep the key private

- The key goes in a file, never on the command line. Ask the user for the path, and never print or read the file yourself
- Generate a code only for an account that the user owns or manages. Each code can open that account
- The file holds only the key, on one line. The secret of a website is base32, so read it as base32. The default is hexadecimal
- An `otpauth://` link is not a key. The key is the value of `secret` in that link

## Read the answer

- `code` keeps the leading zeros. Give this text to the user, never `code_number`, which is the same code as a number
- `seconds_left` tells how long the code of a time stays current. Generate a new one when it is short
- `OATHTOOL_NO_MATCH` with exit 2 is the answer for a wrong code. Only exit 0 means a valid code
- A check accepts only the exact counter or time step by default. For TOTP, a window of 1 also accepts the code just before and just after
- `steps_away` has no sign, so it does not tell whether the clock is early or late
- After a valid HOTP code, use `next_counter` for the next check. oathtool remembers no used code, so the caller refuses a repeated one
