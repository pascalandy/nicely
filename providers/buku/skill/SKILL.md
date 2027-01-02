---
name: buku
description: Save a web address as a bookmark in buku, find saved bookmarks by word, tag, or expression, change their address, title, note, or tags, delete them, rename a tag, and import or export bookmarks of a browser as HTML, XBEL, Markdown, Org, RSS, JSON, or a buku database.
---

# buku

The provider needs `buku` 5.1 or later. It is free, needs no account, and never opens a saved page.
It works on the bookmarks of the user. To work on another database, pass `--database`.
Run `ncly describe buku <command> --json` for flags and result schemas.

## Find

- Use `ncly buku tag list --json` for tag names and bookmark counts. Use `ncly buku random --json` for one random bookmark, or an empty list if the database is empty. The result keeps its original index even when indexes have gaps

- Use `ncly buku search` for words in the address, title, tags, or note. It matches whole words. Add `--deep` for a part of a word
- Several words match when one of them does. Add `--all` to require each one
- Use `ncly buku tagged` for a tag, and `list` for everything. Pass `--limit`, because a collection can hold thousands
- No result exits 0 with a `total` of 0

## Change

- Preview `ncly buku swap 1 2 --dry-run` to exchange two indexes or `ncly buku reorder --dry-run` to renumber all bookmarks by ascending title. Both return the moved bookmarks with their new indexes. List again after writing

- Find the index first, in the same session. After `remove`, buku gives the free index to another bookmark
- Dry-run a change first. It runs on a private copy and shows the bookmarks as they would be
- Give `add` a title, because the provider never reads the page
- `add` refuses a known address, so a repeat after a lost answer adds nothing
- `update` changes only the fields that you give. `--tag` replaces all tags, and `--add-tag` keeps them
- Run `ncly buku update 3 --clear-tags --dry-run` to preview removing every tag from one bookmark. Use it alone. Omit the switch when editing tags, since even `--clear-tags=false` conflicts with `--tag`, `--add-tag`, and `--remove-tag`. An untagged bookmark stays unchanged. Never pass an empty `--tag`
- Change one address with `ncly buku update 3 --url https://example.com/new --title "New page" --dry-run`. Supply the current title to keep it. Without a nonempty title, the provider refuses the change because buku could fetch the page and erase the title
- `remove` needs `--force`, and nothing brings a bookmark back. Ask the user first
- `tag rename` to a tag in use joins both tags. `merged` in the answer says so
- buku stores tags in lowercase

## Move

- Run `ncly buku import Bookmarks --format chromium --dry-run` with a copy of a Chromium Bookmarks file. Buku reads it in a private profile. Every folder needs a name and a children array. Each URL entry needs a name and a nonempty URL. A malformed tree fails with BUKU_INPUT_INVALID before import. An empty tree returns BUKU_NO_BOOKMARKS. Only new addresses are added

- `import` keeps the title and the note of a known address, and adds the new tags. From a `db` file, it adds only new addresses. A repeat is safe
- `import` refuses a file that was cut. A Markdown or Org file has no end mark, so a cut between two lines stays unseen. A cut database is refused by every command
- `import` of HTML or JSON also turns the name of the folder of a bookmark into a tag
- buku skips addresses such as `file://`, `about:`, and `chrome://` in an import, except from a `db` file. Compare `found` with the file
- `export` to `db` keeps everything. Markdown and Org leave out the notes, and Org changes tags with spaces
- Read `altered` and `lost_notes` after an `export`. A title with `&` breaks RSS, and the command then refuses

## Leave to a person

A person opens a bookmark, encrypts or unlocks the database, and imports straight from a browser with `buku` in a terminal.
The provider never refreshes titles or checks links, because that opens every saved page.
