---
name: songsee
description: Draw a WAV or MP3 file as an image, such as a spectrogram, a mel spectrogram, a chromagram, a loudness curve, or a tempo map, to see the pitch, the beats, the structure, or the silence of a song or a recording.
---

# songsee

songsee is free and local. It needs no account or key. Version 0.1.6 or newer is required.

`ncly songsee draw` has nine views. Choose the view from the question:

- `spectrogram`: which frequencies sound at each moment. Use it to find noise, hum, or a cut in the high frequencies
- `mel`: the same on a scale close to hearing. Use it for speech and melody
- `chroma`: the twelve notes of the octave. Use it for chords and key
- `hpss`: sustained sound above, and hits below
- `selfsim`: which moments resemble each other. Use it for verses and choruses
- `loudness`: how loud each moment is. Use it for fades and silence
- `tempogram`: the tempo from 30 to 240 beats per minute
- `mfcc`: the timbre of voices and instruments
- `flux`: how much the sound changes. Use it for note starts and edits

What to know before a call:

- Repeat `--view` to compare views in one grid, filled from left to right in your order
- Each view sets its own contrast. Compare shapes between views or files, never brightness
- `blank` is true when one color fills the image, as for silence
- `drawn_seconds` is shorter than the requested duration when the audio ends first
- Only `spectrogram`, `mel`, and `mfcc` have a frequency band. A band above half the sample rate is refused, because songsee alone would draw the whole spectrum
- FLAC, OGG, M4A, and other formats are refused with `SONGSEE_FORMAT_UNSUPPORTED`. Convert them to WAV first, for example with ncly ffmpeg
- A cut or damaged MP3 or WAV file is refused, because songsee alone can draw the rest and report success. A cut between two MP3 frames shows only when the file lists its frames
- About 28 minutes at 44.1 kHz fit with the default analysis. For a longer file, raise `--hop`, or draw a part
- An existing output needs `--force`, so run `--dry-run` first. It draws and checks the same image, but saves nothing
