package client

import (
	"compress/gzip"
	"context"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Filters by the name that a caller gives.
var filters = map[string]string{"gzip": "--gzip", "gunzip": "--gunzip", "zisofs": "--zisofs"}

const gzipSuffix = ".gz"

// Filter compresses or decompresses stored files. gzip and gunzip also change the name.
func (c Client) Filter(ctx context.Context, call provider.Call, image, wanted, kind string, target Target) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		root, _, err := old.find(wanted)
		if err != nil {
			return edit{}, err
		}
		if old.boots(root) {
			return edit{}, refuse(BootLayoutLost, wanted)
		}
		return edit{
			args: list("-set_filter_r", filters[kind], root),
			touched: func(name string) bool {
				return inside(root)(name) || inside(root)(name+gzipSuffix) || inside(root)(strings.TrimSuffix(name, gzipSuffix))
			},
			check: func(stage string, now *Image) (int, error) {
				if kind == "gunzip" {
					return filtered(ctx, image, now, old, root, kind)
				}
				return filtered(ctx, stage, old, now, root, kind)
			},
		}, nil
	})
}

// filtered counts the files that changed their form, and proves that each one keeps its content.
// packed is the image that holds the compressed form, so gunzip gives the old image there.
func filtered(ctx context.Context, path string, plain, packed *Image, root, kind string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, &RuntimeError{err}
	}
	defer func() { _ = f.Close() }()
	total := 0
	for name, before := range plain.Nodes {
		if before.Type != typeFile || !inside(root)(name) && !inside(root)(name+gzipSuffix) {
			continue
		}
		if after, found := packed.Nodes[name]; found {
			switch {
			case kind == "zisofs" && after.packed && !before.packed:
				total++
			case !before.packed && !after.packed && after.sum != before.sum:
				return 0, broken("the content changed: " + name)
			}
			continue
		}
		after, found := packed.Nodes[name+gzipSuffix]
		if !found {
			return 0, broken("a filtered file is missing: " + name)
		}
		reader, err := gzip.NewReader(contextReader{ctx, after.reader(f)})
		if err != nil {
			return 0, &RuntimeError{err}
		}
		sum, _, err := hash(reader)
		if err != nil || !before.packed && sum != before.sum {
			return 0, broken("the compressed content differs: " + name)
		}
		total++
	}
	return total, nil
}
