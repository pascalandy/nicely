---
name: ddrescue
description: Recover data from a damaged or partly unreadable file or disk image, continue an interrupted rescue, retry its bad areas, merge partial copies, rebuild a lost rescue map, and mark the bad areas of a recovered image.
---

# ddrescue

GNU ddrescue 1.30 or newer is required. It is free, works offline, and needs no account.

It works on regular files only. It refuses a disk, a partition, and any other device. For a failing disk, tell the user that this provider does not cover it.

## Choose a command

- Use `ncly ddrescue copy` for the first rescue of a file, or of one area of it. It also takes only the blocks that another map marks as rescued
- Use `ncly ddrescue resume` to continue an image from its map. It tries bad areas again, reads another area, or takes the good blocks of a second damaged copy
- Use `ncly ddrescue generate` when a partial copy exists but its map is lost
- Use `ncly ddrescue fill` to mark the bad areas of an image with a known text. A search for that text then finds the damaged files
- Use `ncly ddrescue simulate` to test a rescue plan on a good file
- Use `ncly ddrescue copy-within` to repeat a part of a file at another position of a new copy

## Rescue safely

- Keep the image and its map together. The map tells which bytes are real. A bad area holds zeros in a new image
- Rescue the most important area first, then resume without an area for the rest
- `resume` replaces the image and the map, so it needs the consent of the user and `--force`
- Give `resume`, `generate`, and `fill` the same positions as the first copy
- Each run works on private copies beside the outputs. Plan free space for three times the image
- A stopped run keeps the old files and loses its own work. For a large file, rescue one area per run

## Merge two damaged copies

Copy the first one with its map as the domain. Then resume the same image and new map from the second one, with the second map as the domain.

## Read the answer

- Exit 0 does not mean that all data is back. Read `complete`, `bad_bytes`, and `pending_bytes`, and tell the user what is missing
- `pending_bytes` counts blocks that are not tried to the end. A resumed run can still save them
- A generated map is an estimate: it takes every sector of zeros as missing
- `simulate` stops at the last good block of the test map, so it does not simulate a bad end
- `DDRESCUE_FILES_MISMATCH` means that the files are not from the same rescue. Never force a way around it
- After `fill`, a value of `unmapped_bytes` over zero means that the map does not describe the end of the image. That is normal after a copy with `--full-size`. Otherwise the map can be cut

Run `ncly describe ddrescue copy --json` (or another subcommand) for flags and result schemas.
