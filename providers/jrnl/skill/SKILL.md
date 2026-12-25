---
name: jrnl
description: Write a dated entry in a plain-text jrnl journal or diary, find old entries by date, tag, text, or star, count tags and dates, export entries to Markdown, text, XML, JSON, or YAML files, and import another jrnl file.
---

# jrnl

jrnl 4.6 or newer is required. It is free and needs no account.
Each command needs `--config`, the jrnl config file of the user, usually `~/.config/jrnl/jrnl.yaml`.
Without a config, the human runs `jrnl` once in a terminal, because jrnl then asks questions.

## Choose a command

- Use `ncly jrnl list` first, to see the journals of a config. Pass another one than `default` with `--journal`
- Use `ncly jrnl add` for a new entry. Test with `--dry-run` first: it shows the date that jrnl understood
- Write `--date` in English or as `YYYY-MM-DD HH:MM`. jrnl guesses at other languages, and `hier à 15h` gives tomorrow. Check `entry.date` in the answer
- Use `ncly jrnl search` to read entries. Its filters also work with `tags`, `dates`, `export`, and `split`
- Use `ncly jrnl tags` to see which tags exist before you invent one, and `dates` for the days with entries
- Use `ncly jrnl export` for one file with many entries, and `split` for one file per entry
- Use `ncly jrnl import` to merge another jrnl text file

## Know the limits

- A repeated `add` writes a second entry. After a lost answer, run `search` before you add again
- `add` and `import` save the whole journal file again. They refuse when that would change another entry
- `import` skips exact duplicates. It asks for `--force` when the journal itself already holds some, because jrnl removes them too
- A relative journal path in a config starts at the current folder, as in jrnl. Run the command from the right folder
- Filter dates must be `YYYY-MM-DD`. Several tags or texts match when one of them does. Add `--match-all` to require all
- A tag starts with a character of `tagsymbols` in the config, such as `@` or `#`
- `search` without a result exits 0 with a count of 0. `export` and `split` then exit 2 and write nothing
- jrnl cannot write a starred entry as XML
- An encrypted journal, a folder journal, and a Day One journal are refused. The human opens them with `jrnl`
- To edit, delete, or redate an entry, the human runs `jrnl --edit`, `--delete`, or `--change-time` in a terminal
