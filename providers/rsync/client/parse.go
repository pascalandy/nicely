package client

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// itemFormat gives eleven columns of itemized change, the size, and the escaped name.
const itemFormat = "--out-format=%i|%l|%n"

var (
	itemLine = regexp.MustCompile(`^([*<>ch.][a-zA-Z][^|]{9})\|(\d+)\|(.+)$`)
	listLine = regexp.MustCompile(`^([-a-zA-Z?])([-a-zA-Z]{9})[.+@]?\s+(\d+) (\d{4}/\d\d/\d\d \d\d:\d\d:\d\d) (.+)$`)
	escaped  = regexp.MustCompile(`\\#[0-7]{3}`)
)

type item struct {
	code string
	size int64
	name string
}

func (i item) deleted() bool { return strings.HasPrefix(i.code, "*deleting") }
func (i item) created() bool { return strings.HasSuffix(i.code, "+++++++++") }

// unchanged is true for an entry that only the second --itemize-changes reports.
func (i item) unchanged() bool { return i.code[0] == '.' && strings.Trim(i.code[2:], " .") == "" }

// unescape restores the bytes that rsync prints as \#ooo, such as a line feed in a name.
func unescape(name string) string {
	return escaped.ReplaceAllStringFunc(name, func(s string) string {
		n, err := strconv.ParseUint(s[2:], 8, 8)
		if err != nil {
			return s
		}
		return string([]byte{byte(n)})
	})
}

func lines(out []byte) []string {
	text := strings.TrimSuffix(string(out), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// parseItems refuses a line that it does not know, so a drift never reads as "no change".
func parseItems(out []byte) (items []item, skipped int, err error) {
	for _, line := range lines(out) {
		if m := itemLine.FindStringSubmatch(line); m != nil {
			size, err := strconv.ParseInt(m[2], 10, 64)
			if err != nil {
				return nil, 0, drift("size of an itemized change")
			}
			items = append(items, item{code: m[1], size: size, name: unescape(m[3])})
			continue
		}
		switch {
		case strings.HasPrefix(line, "skipping non-regular file "):
			skipped++
		case strings.HasPrefix(line, "created directory "):
		default:
			return nil, 0, drift("unknown line of an itemized change")
		}
	}
	return items, skipped, nil
}

// Entry is one row of rsync --list-only.
type Entry struct {
	Path     string `json:"path"`
	Type     string `json:"type"`
	Size     int64  `json:"size_bytes"`
	Mode     string `json:"mode"`
	Modified string `json:"modified"`
}

func entryType(letter string) string {
	switch letter {
	case "-":
		return "file"
	case "d":
		return "folder"
	case "l":
		return "link"
	default:
		return "other"
	}
}

func parseList(out []byte) ([]Entry, error) {
	entries := []Entry{}
	for _, line := range lines(out) {
		m := listLine.FindStringSubmatch(line)
		if m == nil {
			return nil, drift("unknown line of a listing")
		}
		size, sizeErr := strconv.ParseInt(m[3], 10, 64)
		modified, timeErr := time.Parse("2006/01/02 15:04:05", m[4])
		if sizeErr != nil || timeErr != nil {
			return nil, drift("size or time of a listing")
		}
		if m[1] == "d" && m[5] == "." {
			continue
		}
		entries = append(entries, Entry{
			Path: strings.ToValidUTF8(unescape(m[5]), "\uFFFD"), Type: entryType(m[1]), Size: size,
			Mode: m[2], Modified: modified.Format(time.RFC3339),
		})
	}
	return entries, nil
}
