---
name: whispercpp
description: Transcribe local audio, make subtitles, translate speech into English or identify the spoken language with whisper.cpp.
---

# Local speech recognition

Use an existing whisper.cpp model and a WAV, FLAC, Ogg or MP3 recording. No account, payment or download is needed. Use a multilingual model for non-English audio, translation and language detection.

- Use `text` for plain words and `translate` for an English transcript
- Use `srt` for numbered subtitles, `vtt` for web players and `lrc` for timed lyrics
- Use `json` for model details and timed segments or `csv` for start and end times in milliseconds and text
- Use `detect` to get a language code without saving a transcript

Choose a new output path. A dry run checks paths, audio framing, the GGML model structure and the program. Only execution loads the weights and decodes speech.
