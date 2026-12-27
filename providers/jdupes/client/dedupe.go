package client

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// The Linux and APFS acknowledgements describe operations, not physical savings.
// See sources/extents.txt and sources/manual-notes.txt.
func (c Client) Dedupe(ctx context.Context, call provider.Call, m Matches) error {
	if m.Duplicates == 0 {
		return nil
	}
	end, err := c.run(ctx, call, "-B")
	if err != nil {
		return err
	}
	if len(end.Stderr) > 0 {
		return errResult
	}
	// The source may differ from the scan's first name. Require one
	// acknowledgement per planned inode, including each group's source.
	planned := map[identity]int{}
	for i, group := range m.Groups {
		for _, name := range group {
			planned[key(c.Files[name])] = i + 1
		}
	}
	seen := map[identity]bool{}
	group := 0
	var source identity
	for _, line := range strings.Split(string(end.Stdout), "\n") {
		if line == "" {
			group = 0
			continue
		}
		if len(line) <= 8 {
			return errResult
		}
		path := line[8:]
		info := c.Files[path]
		if info == nil {
			info = c.Files["./"+path]
		}
		if info == nil {
			return errResult
		}
		id := key(info)
		switch line[:8] {
		case "  [SRC] ":
			if seen[id] {
				return errResult
			}
			group = planned[id]
			source = id
		case "  -==-> ":
			if id != source {
				return errResult
			}
		case "  ====> ", "  -##-> ":
		default:
			return errResult
		}
		if group == 0 || planned[id] != group {
			return errResult
		}
		seen[id] = true
	}
	if len(seen) != len(planned) {
		return errResult
	}
	return nil
}
