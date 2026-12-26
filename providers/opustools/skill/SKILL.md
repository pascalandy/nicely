---
name: opustools
description: Make an Opus audio file from WAV, AIFF, FLAC, or raw sound, with tags and a cover, decode an Opus file to WAV or raw samples, and show the tags, length, and bitrate of an Opus file or check it for damage.
---

# opustools

opus-tools is free and local. It needs no account or key. Version 0.2 or newer is required.

- `ncly opustools encode`: make a small file from WAV, AIFF, FLAC, Ogg FLAC, or raw PCM. For other sources, such as MP3 or video, use ncly ffmpeg
- `ncly opustools decode`: get WAV or raw samples back, for a program that cannot read Opus
- `ncly opustools info`: read the tags, the length, and the bitrate of a file, or find out if it is damaged

What to know before a call:

- Opus loses detail. Keep the source, and never decode and encode again only to change a tag
- 96 to 128 kbit/s suit stereo music, and 16 to 32 kbit/s suit speech in mono with `--signal speech`. Without `--bitrate`, the encoder picks a good value
- A real average is often above the target, because the bitrate varies. `--rate-mode cbr` holds it
- A FLAC input keeps its tags and pictures. A new `--title` stands beside the old title, so add `--discard-comments` to replace the tags
- Below 16 kbit/s for each channel, surround sound becomes stereo or mono. Compare `input_channels` with `channels`
- A cut or damaged input is refused, because opusenc alone encodes the rest and reports success. `length_checked` is false for a FLAC file that names no length
- `--ignore-length` reads a WAV file whose header gives a wrong length, as after a crash of the recorder
- Read `messages`: opusenc says there when it can only guess the speakers of a surround file, such as 2.1
- A file with more than 8 channels can be encoded, but opusdec and most players cannot read it
- `decode` gives the sample rate of the original sound, not always 48000. `peak` is 1 at full scale, and a higher `--gain` then clips
- `info` answers with exit 0 for a damaged file. Read `valid` and `problems`
- To prove that a decoder reads a file as the encoder made it, use `--save-range` in both commands and compare the two text files
- An existing output needs `--force`, so run `--dry-run` first. It makes and checks the same file, but saves nothing
- The provider plays no sound and opens no URL. Use ncly mpv to play a file, and download a file before you decode it
