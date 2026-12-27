---
name: piper
description: Turn text or a UTF-8 file into local WAV speech with an existing Piper voice.
---

# Piper

Use the speech program from `piper-tts`. Supply a trusted local `voice.onnx` and its adjacent `voice.onnx.json`. Each voice has its own license. Check it before use. The [voice catalog](https://huggingface.co/rhasspy/piper-voices) lists voices. Nicely never downloads one or starts a server. Voices that fetch g2pW are unsuitable for offline use.

Choose a new destination. Run with `--dry-run` first, then omit that flag to synthesize.

- For a phrase, run `ncly piper text voice.onnx "Good morning" greeting.wav --dry-run`
- For one recording of a document, run `ncly piper file voice.onnx notes.txt notes.wav --dry-run`
- For individual clips, run `ncly piper lines voice.onnx notes.txt clips --dry-run`. Blank lines are skipped. Repeated lines get separate files, starting at `line-000001.wav` in input order
