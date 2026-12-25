package client

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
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

// continued matches the next line of a mount point that holds a line break.
var continued = regexp.MustCompile(`\| +\| +\|$`)

// selected returns the mounts of the table, in its order.
func selected(table []byte, mounts []Mount) ([]Mount, error) {
	found := []Mount{}
	used := make([]bool, len(mounts))
	header := false
	for line := range strings.Lines(string(table)) {
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "+-"):
			continue
		case !strings.HasPrefix(line, "| "):
			return nil, runtimeError()
		case strings.Count(line, "|") == 2:
			// The title of the next group, such as "7 local devices".
			header = true
			continue
		case header:
			header = false
			continue
		case continued.MatchString(line):
			continue
		}
		at := slices.IndexFunc(mounts, func(m Mount) bool { return m.shows(line) })
		for at >= 0 && used[at] {
			next := slices.IndexFunc(mounts[at+1:], func(m Mount) bool { return m.shows(line) })
			if next < 0 {
				at = -1
				break
			}
			at += next + 1
		}
		if at < 0 {
			return nil, runtimeError()
		}
		used[at] = true
		found = append(found, mounts[at])
	}
	return found, nil
}

// shows reports whether line is the row of m. The names of m delimit the
// cells, so a "|" in a name stays part of it.
func (m Mount) shows(line string) bool {
	name, _, _ := strings.Cut(m.MountPoint, "\n")
	rest := line
	for _, cell := range []string{strings.ReplaceAll(name, "\t", "    "), m.Type, m.Device} {
		after, found := strings.CutPrefix(rest, "| "+cell+" ")
		if !found {
			return false
		}
		rest = strings.TrimLeft(after, " ")
	}
	return rest == "|"
}

// filterMounts keeps the mounts whose mount point matches only, when it is
// set, and does not match hide. duf never matches a mount point that holds a
// capital letter, so the client applies these two filters.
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
	return regexp.MustCompile(`(?is)^(?:` + strings.Join(quoted, "|") + `)$`)
}
