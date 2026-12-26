---
name: chromaprint
description: Make the acoustic fingerprint of a song or another audio file, to look it up on AcoustID or MusicBrainz, to find duplicate songs in different formats, or to find a recording inside a long file.
---

# chromaprint

Chromaprint and its program fpcalc are free and local. They need no account or key. Version 1.6.2 or newer is required.

- Use `ncly chromaprint fingerprint` for songs. AcoustID takes `fingerprint` with `duration_seconds`, made with the default options
- Use `ncly chromaprint chunks` for a long recording, such as a radio show, when you need to know where a song plays. Add `--overlap`, so that a match can cross the end of a part
- Only the first 120 seconds count by default. `stopped_at_length` tells that the file is longer. Use `--length 0` for the whole file, above all with `chunks`

## Compare files

- Two copies of one song in different formats give fingerprints that are close, not equal. Never compare the `fingerprint` texts to find duplicates
- Compare `values` from `--raw`: line up the two lists, and count the bits that differ. Few different bits mean the same recording. No command does this comparison
- Compare only fingerprints made with the same algorithm. Algorithm 4 skips the silence at the start. AcoustID accepts only algorithm 2
- Another performance or a live version of a song gives another fingerprint
- Silence gives a fingerprint too, so it proves nothing

## Limits

- Audio needs about 3 seconds, or 8 with algorithm 3. `chunks` leaves out an end that is shorter, and `covered_seconds` shows where it stopped
- A damaged or cut file is refused, because fpcalc often reports a success for it. Use `--allow-damaged` only when the user accepts a partial fingerprint, and then check `analyzed_seconds`. It also helps for a video whose sound ends early
- `length_checked` is false for a file that does not state its length, such as an Ogg, Opus, AAC, WMA, or AC-3 file. A cut end of it stays unseen. Losses under a second stay unseen too
- `--format`, `--rate`, and `--channels` describe samples without a header. A wrong value gives a wrong fingerprint without an error
- `--clock` gives the time of the reading, not a time in the audio
- Commands read local files and never the network. Download a remote file first. The lookup on AcoustID is another service, which needs its own key
