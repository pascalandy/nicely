package client

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// row is one line of -exec lsdl. A device has two numbers in place of a size.
var row = regexp.MustCompile(`^(\S)([-rwxsStT]{9})\+? +\d+ +(\S+) +(\S+) +(\d+(?:, *\d+)?) (\w{3} [ \d]\d (?: \d{4}|\d\d:\d\d)) (.+)$`)

// extentRow is one line of -exec report_lba. A large file has several extents.
var extentRow = regexp.MustCompile(`^File data lba: *(\d+) , *(\d+) , *(\d+) , *(\d+) , (.+)$`)

const timeForm = "Jan 02 15:04:05 2006"

func parseRow(line string) (string, Node, bool) {
	fields := row.FindStringSubmatch(line)
	if fields == nil {
		return "", Node{}, false
	}
	owner, ownerErr := strconv.ParseInt(fields[3], 10, 64)
	group, groupErr := strconv.ParseInt(fields[4], 10, 64)
	node := Node{Type: fields[1][0], Mode: fields[2], Owner: owner, Group: group}
	if ownerErr != nil || groupErr != nil {
		return "", Node{}, false
	}
	if !strings.Contains(fields[5], ",") {
		size, err := strconv.ParseInt(fields[5], 10, 64)
		if err != nil {
			return "", Node{}, false
		}
		node.Size = size
	}
	name, rest, ok := quoted(fields[7])
	if ok && node.Type == typeLink {
		var target string
		if target, ok = strings.CutPrefix(rest, " -> "); ok {
			node.Target, rest, ok = quoted(target)
		}
	}
	return name, node, ok && rest == ""
}

func parseTime(line string) (string, time.Time, bool) {
	stamp, name, found := strings.Cut(line, "  ")
	if !found {
		return "", time.Time{}, false
	}
	when, err := time.Parse(timeForm, stamp)
	path, rest, ok := quoted(name)
	return path, when, err == nil && ok && rest == ""
}

func parseExtent(line string) (string, extent, bool) {
	fields := extentRow.FindStringSubmatch(line)
	if fields == nil {
		return "", extent{}, false
	}
	start, startErr := strconv.ParseInt(fields[2], 10, 64)
	blocks, blocksErr := strconv.ParseInt(fields[3], 10, 64)
	name, rest, ok := quoted(fields[5])
	return name, extent{start, blocks}, ok && rest == "" && startErr == nil && blocksErr == nil
}

// quoted reads the name that starts text. xorriso writes it in shell quotes, with C escapes inside.
func quoted(text string) (value, rest string, ok bool) {
	var body strings.Builder
	for text != "" && (text[0] == '\'' || text[0] == '"') {
		end := strings.IndexByte(text[1:], text[0])
		if end < 0 {
			return "", "", false
		}
		body.WriteString(text[1 : end+1])
		text = text[end+2:]
		ok = true
	}
	value, clean := unescape(body.String())
	return value, text, ok && clean
}

var escapes = map[byte]byte{'a': '\a', 'b': '\b', 'e': 0x1b, 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t', 'v': '\v', '\\': '\\'}

func unescape(text string) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' {
			out.WriteByte(text[i])
			continue
		}
		if i++; i >= len(text) {
			return "", false
		}
		if plain, known := escapes[text[i]]; known {
			out.WriteByte(plain)
			continue
		}
		if i+3 > len(text) {
			return "", false
		}
		value, err := strconv.ParseUint(text[i:i+3], 8, 8)
		if err != nil {
			return "", false
		}
		out.WriteByte(byte(value))
		i += 2
	}
	return out.String(), true
}

// field returns the text after the label of a report line, such as "Volume Id    : ".
func field(lines []string, label string) string {
	for _, line := range lines {
		if name, value, found := strings.Cut(line, ":"); found && strings.TrimSpace(name) == label {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func lines(text string) []string {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}
