package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"regexp"
)

var (
	listStart = regexp.MustCompile(`(?i)<dl[\s>]`)
	listEnd   = regexp.MustCompile(`(?i)</dl>`)
	pageStart = regexp.MustCompile(`(?i)<html[\s>]`)
	pageEnd   = regexp.MustCompile(`(?i)</html>`)
	linkStart = regexp.MustCompile(`(?i)<a\s`)
	linkEnd   = regexp.MustCompile(`(?i)</a>`)
	// The marks start a line with a bookmark. buku reads Markdown without a dash, and Org headings of each level.
	markdownMark = regexp.MustCompile(`^(?:- |\[|<)`)
	orgMark      = regexp.MustCompile(`^\*+ `)
	// markdownLine and orgLine match one whole bookmark, as buku reads and writes it.
	markdownLine = regexp.MustCompile(`^(?:- )?(?:\[.*\]\(.*\)|<.*>)(?:\s+<!-- TAGS: .* -->)?\s*$`)
	orgLine      = regexp.MustCompile(`^\*+ (?:\[\[.*\]\](?:\s+:.*:)?\s*$|[^\[]*$)`)
)

// cutFile reports a file that ends too early. buku reads the bookmarks before the cut, and reports a success.
// JSON, RSS, and Atom need no check here, because buku cannot parse a part of them.
// Markdown and Org have no end mark, so only a cut inside the last line shows.
func cutFile(kind, path string) (bool, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	count := func(e *regexp.Regexp) int { return len(e.FindAllIndex(content, -1)) }
	switch kind {
	case "html":
		return count(listStart) > count(listEnd) || count(pageStart) > count(pageEnd) || count(linkStart) > count(linkEnd), nil
	case "xbel":
		return !bytes.HasSuffix(bytes.TrimSpace(content), []byte("</xbel>")), nil
	case "md":
		return cutLine(content, markdownMark, markdownLine), nil
	case "org":
		return cutLine(content, orgMark, orgLine), nil
	case "db":
		// With a write-ahead log, the pages of the file itself can lag behind.
		if _, err := os.Stat(path + "-wal"); errors.Is(err, fs.ErrNotExist) {
			return cutDatabase(content), nil
		}
	}
	return false, nil
}

func cutLine(content []byte, mark, whole *regexp.Regexp) bool {
	last := content[bytes.LastIndexByte(content, '\n')+1:]
	return mark.Match(last) && !whole.Match(last)
}

// cutDatabase compares the size of an SQLite file with the number of pages in its header.
func cutDatabase(content []byte) bool {
	if len(content) < 100 || !bytes.HasPrefix(content, []byte("SQLite format 3\x00")) {
		return false // buku itself refuses such a file.
	}
	size := int64(binary.BigEndian.Uint16(content[16:]))
	if size == 1 {
		size = 65536
	}
	// The number is valid only when both counters of changes agree.
	if !bytes.Equal(content[24:28], content[92:96]) {
		return false
	}
	return int64(len(content)) < size*int64(binary.BigEndian.Uint32(content[28:]))
}
