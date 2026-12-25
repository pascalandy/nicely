package client

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Row is one line of a list. Its keys depend on the list.
type Row = map[string]any

// list describes how mkvmerge prints one list.
type list struct {
	option string
	// header is a part of the lines before the rows. No line may follow another shape.
	header *regexp.Regexp
	row    *regexp.Regexp
	keys   []string
}

var tableRule = `^-+(\+-+)+$`

// lists maps the last word of each command to its list, as sources/mkvmerge-lists.txt shows it.
var lists = map[string]list{
	"types": {
		"--list-types", regexp.MustCompile(`^Supported file types:$`),
		regexp.MustCompile(`^  (.+?) \[([a-z0-9+ -]+)\]$`),
		[]string{"name", "extensions"},
	},
	"languages": {
		"--list-languages", regexp.MustCompile(`^English language name +\|.*$|` + tableRule),
		regexp.MustCompile(`^(.+?) *\| *([a-z-]*) *\| *([a-z-]*) *\| *([a-z-]*) *$`),
		[]string{"name", "iso639_3", "iso639_2", "iso639_1"},
	},
	"stereo-modes": {
		"--list-stereo-modes", regexp.MustCompile(`^Number \| Symbolic name.*$|` + tableRule),
		regexp.MustCompile(`^ *(\d+) \| (\S+) *\| (.+?) *$`),
		[]string{"number", "name", "description"},
	},
	"audio-emphases": {
		"--list-audio-emphasis", regexp.MustCompile(`^Number \| Symbolic name.*$|` + tableRule),
		regexp.MustCompile(`^ *(\d+) \| (\S+) *\| (.+?) *$`),
		[]string{"number", "name", "description"},
	},
	"features": {
		"--capabilities", regexp.MustCompile(`^VERSION=mkvmerge v.*$`),
		regexp.MustCompile(`^([A-Z0-9_]+)$`),
		[]string{"name"},
	},
}

// List gives the rows of one list. A row stays when one of its texts holds find, in any case.
func (c Client) List(ctx context.Context, call provider.Call, name, find string) ([]Row, error) {
	l := lists[name]
	ended, err := c.exec(ctx, call, "", l.option)
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, errFailed
	}
	rows, headers, total := []Row{}, 0, 0
	for line := range strings.Lines(string(ended.Stdout)) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		if total == 0 && l.header.MatchString(line) {
			headers++
			continue
		}
		match := l.row.FindStringSubmatch(line)
		if match == nil {
			return nil, errShape
		}
		total++
		if find != "" && !strings.Contains(strings.ToLower(strings.Join(match[1:], "\n")), strings.ToLower(find)) {
			continue
		}
		row := Row{}
		for i, key := range l.keys {
			switch key {
			case "number":
				row[key], _ = strconv.Atoi(match[i+1])
			case "extensions":
				row[key] = strings.Fields(match[i+1])
			default:
				row[key] = match[i+1]
			}
		}
		rows = append(rows, row)
	}
	// Only a build without optional features gives an empty list.
	if headers == 0 || total == 0 && name != "features" {
		return nil, errShape
	}
	return rows, nil
}
