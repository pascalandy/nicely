---
name: rsgain
description: Measure how loud songs are, make songs or a whole album play at the same volume with ReplayGain tags, and remove these tags, without changing the sound.
---

# rsgain

rsgain 3.8 or newer is required. It is free, works offline, and needs no account. On Arch Linux, the user installs it from the AUR with `yay -S rsgain`.

## Choose a command

- Use `ncly rsgain scan` to compare how loud files are, or to know the gain that they need. It changes nothing
- Use `ncly rsgain tag` for a single song, or for songs that people play in a mix
- Use `ncly rsgain album tag` for the songs of one album. Pass all of them in one call, so the quiet songs stay quieter than the loud ones
- Use `ncly rsgain album scan` to see the gain of an album before the change
- Use `ncly rsgain untag` to remove the gain of a song and of its album

## Before a change

- The tags only advise the player. The audio data stays the same, and a player that ignores ReplayGain sounds as before. To change the sound itself, use another tool
- `tag` and `untag` replace the original file, or write a copy with `--output`. `album tag` always replaces the original files. A replacement needs `--force`, so ask the user first
- `tag` drops the album gain that a file had. Use `album tag` on the whole album to keep one
- Do not change the target loudness unless the user asks. -18 LUFS is the ReplayGain standard, and one library needs one target
- Prevent clipping only for a player that does not do it alone. It makes a quiet song with loud peaks quieter than the others

## Read the answer

- `loudness_lufs` is negative, and closer to 0 means louder. `gain_db` is what the player adds
- `measurable` is false for silence and for audio under 0.4 seconds. The gain is then 0
- `clipping_adjusted` is true when the gain is lower than the target asks for
- `ape_gain_left` is true when an MP3 file keeps ReplayGain values in an APE tag, such as those of mp3gain. rsgain cannot remove them, and some players read them first
- `opus_header_gain_db` is the gain that the header of an Opus file had. A write of tags clears it, so tell the user when it is not 0. `untag` keeps it
- When `album tag` fails after some songs, `results` shows which ones have new tags. Run it again on the whole album

## Formats

The commands accept FLAC, MP3, MP2, Ogg Vorbis, Opus, M4A, MP4, WAV, and AIFF files, up to 2 GB each. They refuse a cut or damaged file, because rsgain measures only its first part and reports a success. One case stays unseen: an MP3 or MP2 file cut exactly between two frames, whose header gives no frame count. rsgain itself also reads WMA, WavPack, APE, and Matroska, which these commands refuse.
