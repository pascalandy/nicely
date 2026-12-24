---
name: fd
description: Find local files and folders by name, type, size, or age, list their details, or print them through a template.
---

# fd

`fd` 10.5.2 or newer is required. It needs no account, key, or payment.
A search skips hidden entries and entries that ignore files exclude, including the global ignore file of the user. Add `--hidden` and `--no-ignore` before you conclude that a file does not exist.

- Use `ncly fd find` to get matching paths. A folder ends with `/`
- Use `ncly fd exists` for a yes or no. No match is a success with `found: false`
- Use `ncly fd list` for the type, size, mode, modification time, and link target of each match
- Use `ncly fd format` to print a part of each path, such as its name without extension

Read `truncated`, `search_errors`, and `non_utf8` before you trust a result as complete. They report matches over `--max-results`, folders that `fd` could not read, and names that JSON cannot hold.

This provider runs no command on a match. Read `matches`, then run your own command on the paths that you chose.
To search text inside files, use another tool.
