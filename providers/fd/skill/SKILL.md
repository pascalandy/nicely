---
name: fd
description: Find local files and folders by name, type, size, or age, list their details, print them through a template, or run a command on each match.
---

# fd

`fd` 10.5.2 or newer is required. It needs no account, key, or payment.
A search skips hidden entries and entries that ignore files exclude, including the global ignore file of the user. Add `--hidden` and `--no-ignore` before you conclude that a file does not exist.

- Use `ncly fd find` to get matching paths. A folder ends with `/`
- Use `ncly fd exists` for a yes or no. No match is a success with `found: false`
- Use `ncly fd list` for the type, size, mode, modification time, and link target of each match
- Use `ncly fd format` to print a part of each path, such as its name without extension
- Use `ncly fd exec` to run a command once per match. Each match has its own result
- Use `ncly fd exec-batch` to run one command with all matches as arguments, such as `wc -l`

Read `truncated`, `search_errors`, and `non_utf8` before you trust a result as complete. They report matches over `--max-results`, folders that `fd` could not read, and names that JSON cannot hold.

`exec` and `exec-batch` run the command that you give, which can change files, use the network, or bill. Run each with `--dry-run` first and read `matches`. Put the command after `--`, with `--json` before it. After a failure, check what the command changed before you run it again.
To search text inside files, use another tool.
