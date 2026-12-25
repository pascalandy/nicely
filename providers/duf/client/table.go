package client

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// tableWidth is over the longest row, because duf wraps a cell that exceeds a share of it.
const tableWidth = "1000000"

// Mount is one mounted device, with the exact numbers of duf -json.
type Mount struct {
	Device     string `json:"device"`
	Group      string `json:"device_type"`
	MountPoint string `json:"mount_point"`
	Type       string `json:"fs_type"`
	Options    string `json:"opts"`
	Total      uint64 `json:"total"`
	Free       uint64 `json:"free"`
	Used       uint64 `json:"used"`
	Inodes     uint64 `json:"inodes"`
	InodesFree uint64 `json:"inodes_free"`
	InodesUsed uint64 `json:"inodes_used"`
	Blocks     uint64 `json:"blocks"`
	BlockSize  uint64 `json:"block_size"`
}

// decode reads duf -json, and refuses an entry that lacks a field.
func decode(stdout []byte) ([]Mount, error) {
	var raw []map[string]json.RawMessage
	mounts := []Mount{}
	if json.Unmarshal(stdout, &raw) != nil || raw == nil || json.Unmarshal(stdout, &mounts) != nil {
		return nil, runtimeError()
	}
	for _, entry := range raw {
		for _, name := range []string{
			"device", "device_type", "mount_point", "fs_type", "opts", "total", "free", "used",
			"inodes", "inodes_free", "inodes_used", "blocks", "block_size",
		} {
			if value, found := entry[name]; !found || string(value) == "null" {
				return nil, runtimeError()
			}
		}
	}
	return mounts, nil
}

// selected returns the mounts of the table, in its order. A row is one line
// that holds a type, then the lines that continue its cells.
func selected(table []byte, mounts []Mount) ([]Mount, error) {
	types := []string{}
	for _, m := range mounts {
		types = append(types, regexp.QuoteMeta(m.Type))
	}
	starts := regexp.MustCompile(`\| (?:` + strings.Join(types, "|") + `) *\|`)
	rows, header := [][]string{}, false
	for line := range strings.Lines(string(table)) {
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "+-"):
		case !strings.HasPrefix(line, "| "):
			return nil, runtimeError()
		case strings.Count(line, "|") == 2:
			// The title of the next group, such as "7 local devices".
			header = true
		case header:
			header = false
		case starts.MatchString(line):
			rows = append(rows, []string{line})
		case len(rows) == 0:
			return nil, runtimeError()
		default:
			rows[len(rows)-1] = append(rows[len(rows)-1], line)
		}
	}
	found, used := []Mount{}, make([]bool, len(mounts))
	for _, row := range rows {
		at := match(row, mounts, used)
		if at < 0 {
			return nil, runtimeError()
		}
		used[at] = true
		found = append(found, mounts[at])
	}
	return found, nil
}

// match returns the unused mount of a row, or -1. A whole name on one line
// wins. duf wraps some names, and changes a tab and a line break, so other
// rows are compared by their visible characters. A row that several of these
// names fit has no safe answer.
func match(row []string, mounts []Mount, used []bool) int {
	at, visible := -1, visibleRunes(row...)
	for i, m := range mounts {
		if used[i] {
			continue
		}
		if name, fits := m.name(row[0]); fits && len(row) == 1 && name == strings.TrimRight(m.MountPoint, " ") {
			return i
		}
		if visible != visibleRunes(m.MountPoint, m.Type, m.Device) {
			continue
		}
		if at >= 0 {
			at = len(mounts)
			continue
		}
		at = i
	}
	if at == len(mounts) {
		return -1
	}
	return at
}

// visibleRunes returns the sorted characters of the cells, without spaces,
// control characters, and the border of the table.
func visibleRunes(cells ...string) string {
	runes := slices.DeleteFunc([]rune(strings.Join(cells, "")), func(r rune) bool {
		return r == '|' || unicode.IsSpace(r) || unicode.IsControl(r)
	})
	slices.Sort(runes)
	return string(runes)
}

// onTop keeps one mount for each mount point. The last one mounted there is
// the one in use, and duf reads its numbers for each of them. A path selects
// the first one in duf, so replace puts the one in use in its place.
func onTop(selection, mounts []Mount, replace bool) []Mount {
	last := map[string]int{}
	for i, m := range mounts {
		last[m.MountPoint] = i
	}
	kept, seen := []Mount{}, map[string]bool{}
	for _, m := range selection {
		top := mounts[last[m.MountPoint]]
		if seen[m.MountPoint] || m != top && !replace {
			continue
		}
		seen[m.MountPoint] = true
		kept = append(kept, top)
	}
	return kept
}

// name returns the first cell of a row whose other cells are those of m. It
// reads them from the end, so a "|" in a name stays part of it.
func (m Mount) name(line string) (string, bool) {
	rest, fits := strings.CutSuffix(line, " |")
	for _, cell := range []string{m.Device, m.Type} {
		if fits {
			rest, fits = strings.CutSuffix(strings.TrimRight(rest, " "), " | "+strings.TrimRight(cell, " "))
		}
	}
	return strings.TrimRight(strings.TrimPrefix(rest, "| "), " "), fits
}

// filterMounts keeps the mounts whose mount point matches only, when it is
// set, and does not match hide. duf never matches a mount point that holds a
// capital letter, so the client applies these two filters, with exact case.
func filterMounts(mounts []Mount, only, hide []string) []Mount {
	keep, drop := pattern(only), pattern(hide)
	return slices.DeleteFunc(mounts, func(m Mount) bool {
		return len(only) > 0 && !keep.MatchString(m.MountPoint) || len(hide) > 0 && drop.MatchString(m.MountPoint)
	})
}

// pattern joins globs. A * matches any text, also a slash, and a ? matches one character.
func pattern(globs []string) *regexp.Regexp {
	quoted := make([]string, len(globs))
	for i, glob := range globs {
		quoted[i] = strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(glob))
	}
	return regexp.MustCompile(`(?s)^(?:` + strings.Join(quoted, "|") + `)$`)
}
