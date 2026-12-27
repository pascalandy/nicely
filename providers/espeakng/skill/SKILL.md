---
name: espeakng
description: Make WAV speech, inspect pronunciations and compile local eSpeak NG language data.
---

# eSpeak NG

Use eSpeak NG 1.52.0 or newer locally. No account or network is needed.
Text appears in process arguments. Keep sensitive text out of calls.

- Run `ncly espeakng voices` to choose an installed voice. Use an exact installed language, alias, file ID or variant, such as `--voice fr`, `gmw/en` or `en+Storm`. Supply plain UTF-8 text with a letter or number, up to 16384 bytes
- Use `phonemes` for mnemonics, `ipa` for phonetic spelling or `trace` to see how rules apply to a word
- Try `ncly espeakng render hello hello.wav --dry-run` before writing. Use `split` for a ZIP of one-minute WAV segments or `save` for a mnemonic text file
- Compile only trusted source files in a dedicated working directory. Use `dictionary` or `debug` with en_list and en_rules for English. Debug adds source line numbers
- Use `intonations` with intonation, or `tables` with a self-contained phonemes file for a ZIP of compiled tables
- Give each compiler a destination. Dry runs compile private copies and check the result without publishing it. Only en_list and en_rules supply dictionary entries and groups. Dictionary entries can include flags, phrases and punctuation. Rules can define letter groups and replacements. Supply complete tunes s1, c1, q1 and e1 with pitch and nucleus settings. Phoneme tables can declare IPA, voicing and additional tables based on earlier ones. External references and includes are unsupported. Use `--force` only to replace a known output

The voice list is unfiltered. Split targets one minute at a sentence boundary. Save writes mnemonic text.
Use regular UTF-8 files up to 8 MiB each with lines up to 512 bytes. Avoid symlinks.
For a minimal dictionary use `hello h@loU` in en_list and two lines in en_rules, `.group a` then `a a`.
For a table put `phoneme aa`, `vwl`, `length 100` and `endphoneme` on separate lines.
For each tune write `tune s1`, `prehead 20 30` and `endtune` on separate lines, changing the name for each block.
Keep en_extra and en_listx separate. The compiler ignores them and protects them from replacement.
