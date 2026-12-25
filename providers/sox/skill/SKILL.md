---
name: sox
description: Convert, trim, join, mix, split, and clean up audio files, change their volume, speed, pitch, or sample rate, apply effects such as reverb or a filter, make tones or silence, record or play sound, measure loudness, or draw a spectrogram.
---

# sox

SoX is free and local. It needs no account or key. Version 14.8.0.1 or newer is required, which is the SoX_ng continuation. The Homebrew formula `sox` is older, so use `sox_ng` there.

- Use `ncly sox convert` for one file: its type, sample rate, channels, bits, level, or comments
- Use `ncly sox effect` to change the sound: trim, fade, speed, pitch, filters, compression, reverb, and about sixty more. Effects run in the order that you give them
- Use `ncly sox combine` to put files one after the other, to mix them, or to merge mono files into channels
- Use `ncly sox split` to cut a long recording at a fixed length or at its silences
- Use `ncly sox noise profile` on a second of background noise, then `ncly sox noise reduce` with that profile
- Use `ncly sox generate` for a test tone, noise, or silence
- Use `ncly sox inspect` to check that files are whole, `ncly sox stats` for levels and loudness, and `ncly sox spectrogram` or `ncly sox spectrum` for frequencies
- Use `ncly sox plot` to see the response of a filter before you apply it. It writes a script for gnuplot or Octave, or bare numbers
- Use `ncly sox play` and `ncly sox record` on a machine with an audio device. A recording has a fixed length
- Use `ncly sox list effects <name>` before you use an effect that you do not know. It shows the values and their ranges

## Before a call

- An existing output needs `--force`, so run `--dry-run` first. It does the whole work on private files, except for a recording, and saves nothing
- M4A, WMA, APE, and video files are not read here. Extract their audio with `ncly ffmpeg` first. sox writes no Opus file either
- For FLAC only, `ncly flac` has more options, and for MP3 only, `ncly lame`
- Raw samples have no header, so give their rate and encoding to `ncly sox convert`. Other commands need the converted file
- A WAV output keeps the encoding of its input when it can. So a GSM or A-law input gives a WAV file that few players open. Add `--bits 16` for a plain one
- The files of one `combine` need the same sample rate, and the same number of channels unless you mix, merge, or multiply them
- A cut or damaged file gives `SOX_AUDIO_INVALID`. `--allow-damaged` keeps what sox can read. `--ignore-length` is for a WAV file whose header declares too few samples
- A result longer than one day is refused, because it would fill the disk
- `ladspa` runs the code of a plugin file. Use only a plugin that the user trusts

## Reading the answer

- `same_audio` is true when the output has the exact samples of the input. It is false after a lossy type, dither, or an effect
- `clipped_samples` above 0 means audible distortion. Lower the level with `--effect "gain -3"` before the effect, or with `--volume`
- `comments_kept` is false when the output type drops the tags of the input
- `length_verified` is false for a type that cannot prove its own length, such as GSM, IRCAM, or most MP3 files. A cut there can stay unseen
- `messages` holds what sox said about the work, in its own words
- `peak` and `rms` go from 0 to 1, where 1 is full scale
