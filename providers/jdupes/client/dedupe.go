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
	count := 0
	for _, line := range strings.Split(string(end.Stdout), "\n") {
		switch {
		case strings.HasPrefix(line, "  ====> "), strings.HasPrefix(line, "  -##-> "):
			count++
		case line == "", strings.HasPrefix(line, "  [SRC] "), strings.HasPrefix(line, "  -==-> "):
		default:
			return errResult
		}
	}
	if count != m.Duplicates {
		return errResult
	}
	return nil
}
