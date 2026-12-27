# Audio providers

Which audio providers live in this repository, and what do they require?

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `atomicparsley` | external | `atomicparsley` | none | none | Inspect MPEG-4 files and edit or extract metadata | Distilled; verified with `just distill verify` |
| `chromaprint` | external | `fpcalc` | none | none | Make acoustic fingerprints that recognize the same recording in different audio files | Distilled; verified with `just distill verify` |
| `ffmpegnormalize` | external | `ffmpeg-normalize`, `ffmpeg` | none | none | Normalize audio by loudness, peak, RMS or preset, plan a run, preserve album dynamics or tag a media copy | Distilled; verified with `just distill verify` |
| `flac` | external | `flac` | none | none | Encode, decode, verify, and analyze local FLAC audio files | Distilled; verified with `just distill verify` |
| `lame` | external | `lame` | none | none | Encode and decode local audio and list ID3 genres | Distilled; verified with `just distill verify` |
| `m4btool` | external | `m4b-tool`, `php`, `ffmpeg`, `mp4art`, `mp4chaps`, `mp4info`, `mp4tags` | none | none | Merge and split local audiobooks, adjust chapters, and edit tags | Distilled; verified with `just distill verify` |
| `opustools` | external | `opusenc`, `opusdec`, `opusinfo` | none | none | Encode WAV, AIFF, FLAC, and raw audio as Opus, decode Opus, and describe and check Opus files | Distilled; verified with `just distill verify` |
| `piper` | external | `piper` | none | none | Synthesize local speech with a Piper voice | Distilled; verified with `just distill verify` |
| `rsgain` | external | `rsgain` | none | none | Measure the loudness of music, and write or remove ReplayGain tags | Distilled; verified with `just distill verify` |
| `songsee` | external | `songsee` | none | none | Draw WAV and MP3 audio as spectrograms and eight other views | Distilled; verified with `just distill verify` |
| `sox` | external | `sox` | none | none | Convert, edit, combine, split, measure, generate, play, and record audio with SoX | Distilled; verified with `just distill verify` |
| `whispercpp` | external | `whisper-cli` | none | none | Transcribe speech to text, subtitles, JSON or CSV, translate to English, and detect the language with a local model | Distilled; verified with `just distill verify` |
