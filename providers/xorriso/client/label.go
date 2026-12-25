package client

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Label is one text of the volume descriptor.
type Label struct{ Command, Value string }

// SetLabels changes texts of the volume descriptor.
func (c Client) SetLabels(ctx context.Context, call provider.Call, image string, labels []Label, target Target) (Written, error) {
	if len(labels) == 0 {
		return Written{}, refuse(NothingToSet, "label")
	}
	for _, label := range labels {
		limit := 128
		if label.Command == "-volid" || label.Command == "-system_id" {
			limit = 32
		}
		if len(label.Value) > limit || strings.ContainsAny(label.Value, "\x00\n") {
			return Written{}, refuse(BadValue, label.Value)
		}
	}
	return c.rewrite(ctx, call, image, target, func(*Image) (edit, error) {
		change := edit{touched: func(string) bool { return false }}
		for _, label := range labels {
			change.args = append(change.args, label.Command, label.Value)
		}
		change.check = func(_ string, now *Image) (int, error) {
			texts := map[string]string{
				"-volid": now.VolumeID, "-volset_id": now.VolumeSetID, "-publisher": now.Publisher,
				"-application_id": now.Application, "-system_id": now.System,
			}
			for _, label := range labels {
				if !sameLabel(label.Value, texts[label.Command]) {
					return 0, broken("another text for " + label.Command)
				}
			}
			return len(labels), nil
		}
		return change, nil
	})
}

// sameLabel compares two labels as xorriso stores them: in capital letters, with an underscore for other characters.
func sameLabel(want, got string) bool {
	plain := func(text string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return '_'
		}, strings.ToUpper(strings.TrimSpace(text)))
	}
	return plain(want) == plain(got)
}
