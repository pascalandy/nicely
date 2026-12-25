package client

import (
	"context"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Add stores a local file or folder at a new place of an image.
func (c Client) Add(ctx context.Context, call provider.Call, image, source, wanted string, target Target) (Written, error) {
	if err := c.readySource(ctx, call, source, target); err != nil {
		return Written{}, err
	}
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		change, _, err := adding(ctx, old, source, wanted)
		return change, err
	})
}

func (c Client) readySource(ctx context.Context, call provider.Call, source string, target Target) error {
	if err := c.ready(ctx, call); err != nil {
		return err
	}
	if err := guard(source); err != nil {
		return err
	}
	return checkOutside(source, target.Output)
}

func adding(ctx context.Context, old *Image, source, wanted string) (edit, string, error) {
	local, err := readLocal(ctx, source, nil)
	if err != nil {
		return edit{}, "", err
	}
	root, err := place(source, wanted, local)
	if err != nil {
		return edit{}, "", err
	}
	for below, node := range local {
		name := join(root, below)
		if entry, found := old.Nodes[name]; found && node.kind == typeFolder && entry.Type == typeFolder {
			continue
		}
		if err := old.vacant(name); err != nil {
			return edit{}, "", err
		}
	}
	return edit{
		args: storing("-overwrite", "nondir", "-map", platform.FileArg(source), root),
		touched: func(name string) bool {
			_, added := local[strings.TrimPrefix(strings.TrimPrefix(name, root), "/")]
			return inside(root)(name) && added || inside(name)(root)
		},
		check: func(_ string, now *Image) (int, error) { return 0, checkStored(local, root, now) },
	}, root, nil
}

// Update makes an entry of an image a copy of a local file or folder. It also removes what the folder no longer holds.
func (c Client) Update(ctx context.Context, call provider.Call, image, source, wanted string, target Target) (Written, error) {
	if err := c.readySource(ctx, call, source, target); err != nil {
		return Written{}, err
	}
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		local, err := readLocal(ctx, source, nil)
		if err != nil {
			return edit{}, err
		}
		root, err := entryPath(wanted)
		if err != nil {
			return edit{}, err
		}
		if _, found := old.Nodes[root]; !found {
			if err := old.vacant(root); err != nil {
				return edit{}, err
			}
		}
		if root == "/" && local[""].kind != typeFolder {
			return edit{}, refuse(EntryExists, root)
		}
		return edit{
			args:    storing("-update_r", platform.FileArg(source), root),
			touched: around(root),
			check: func(_ string, now *Image) (int, error) {
				for name, node := range now.Nodes {
					_, known := local[strings.TrimPrefix(strings.TrimPrefix(name, root), "/")]
					if inside(root)(name) && !known && node.Type != typeCatalog {
						return 0, broken("an old entry stays: " + name)
					}
				}
				return 0, checkStored(local, root, now)
			},
		}, nil
	})
}

// Range is a part of a file, in bytes.
type Range struct{ Offset, Count int64 }

func (r Range) check(size int64) error {
	if r.Offset < 0 || r.Count < 1 || r.Offset > size || r.Count > size-r.Offset {
		return refuse(BadRange, strconv.FormatInt(r.Offset, 10)+" + "+strconv.FormatInt(r.Count, 10))
	}
	return nil
}
