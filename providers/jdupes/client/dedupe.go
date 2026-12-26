package client

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Dedupe checks each Linux same-extents acknowledgement against the scan.
// The arrows in sources/extents.txt report requests, not physical space saved.
func (c Client) Dedupe(ctx context.Context, call provider.Call, m Matches) error {
	if m.Duplicates == 0 {
		return nil
	}
	var expected strings.Builder
	for _, group := range m.Groups {
		for i, path := range group {
			if strings.ContainsAny(path, "\r\n") {
				return ErrInput
			}
			if i == 0 {
				expected.WriteString("  [SRC] ")
			} else {
				expected.WriteString("  ====> ")
			}
			expected.WriteString(path + "\n")
		}
		expected.WriteString("\n")
	}
	end, err := c.run(ctx, call, "-B")
	if err != nil {
		return err
	}
	if len(end.Stderr) > 0 || string(end.Stdout) != expected.String() {
		return errResult
	}
	return nil
}
