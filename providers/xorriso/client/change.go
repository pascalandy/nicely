package client

import (
	"context"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// AddBytes stores a part of a local file as a new entry.
func (c Client) AddBytes(ctx context.Context, call provider.Call, image, source string, part Range, wanted string, target Target) (Written, error) {
	if err := c.readySource(ctx, call, source, target); err != nil {
		return Written{}, err
	}
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		name, err := entryPath(wanted)
		if err != nil {
			return edit{}, err
		}
		if err := old.vacant(name); err != nil {
			return edit{}, err
		}
		if err := platform.CheckRegularInput(source); err != nil {
			return edit{}, fileError(err, source, BadInput)
		}
		f, err := os.Open(source)
		if err != nil {
			return edit{}, fileError(err, source, "")
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			return edit{}, fileError(err, source, "")
		}
		if err := part.check(info.Size()); err != nil {
			return edit{}, err
		}
		want, _, err := hash(contextReader{ctx, io.NewSectionReader(f, part.Offset, part.Count)})
		if err != nil {
			return edit{}, fileError(err, source, "")
		}
		return edit{
			args:    storing("-cut_out", platform.FileArg(source), number(part.Offset), number(part.Count), name),
			touched: around(name),
			check: func(_ string, now *Image) (int, error) {
				if entry := now.Nodes[name]; entry.Size != part.Count || entry.sum != want {
					return 0, refuse(InputChanged, source)
				}
				return 0, nil
			},
		}, nil
	})
}

func number(value int64) string { return strconv.FormatInt(value, 10) }

// Remove deletes entries, each with what it holds.
func (c Client) Remove(ctx context.Context, call provider.Call, image string, names []string, target Target) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		var gone []string
		for _, name := range names {
			entry, _, err := old.find(name)
			if err != nil {
				return edit{}, err
			}
			if entry == "/" {
				return edit{}, refuse(BadEntry, name)
			}
			if old.catalog(entry) || old.boots(entry) {
				return edit{}, refuse(BootLayoutLost, name)
			}
			gone = append(gone, entry)
		}
		return edit{
			args: list("-rm_r", gone...),
			touched: func(name string) bool {
				for _, entry := range gone {
					if inside(entry)(name) {
						return true
					}
				}
				return false
			},
			check: func(_ string, now *Image) (int, error) {
				for _, entry := range gone {
					if err := now.absent(entry); err != nil {
						return 0, err
					}
				}
				return 0, nil
			},
		}, nil
	})
}

func (im *Image) absent(name string) error {
	if _, stays := im.Nodes[name]; stays {
		return broken("an entry stays: " + name)
	}
	return nil
}

func (im *Image) catalog(name string) bool { return im.Nodes[name].Type == typeCatalog }

// boots tells whether a boot image is an entry or lies below it.
func (im *Image) boots(entry string) bool {
	for _, boot := range im.Boot {
		if boot.Path != "" && inside(entry)(boot.Path) {
			return true
		}
	}
	return false
}

// Move gives an entry another path.
func (c Client) Move(ctx context.Context, call provider.Call, image, from, to string, target Target) (Written, error) {
	return c.transfer(ctx, call, image, from, to, target, "-move")
}

// Clone stores a second entry with the same content. It shares the blocks of the first one.
func (c Client) Clone(ctx context.Context, call provider.Call, image, from, to string, target Target) (Written, error) {
	return c.transfer(ctx, call, image, from, to, target, "-clone")
}

func (c Client) transfer(ctx context.Context, call provider.Call, image, from, to string, target Target, command string) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		first, _, err := old.find(from)
		if err != nil {
			return edit{}, err
		}
		second, err := entryPath(to)
		if err != nil {
			return edit{}, err
		}
		if first == "/" || inside(first)(second) && first != second {
			return edit{}, refuse(BadEntry, to)
		}
		if err := old.vacant(second); err != nil {
			return edit{}, err
		}
		moves := command == "-move"
		if old.catalog(first) || moves && old.boots(first) {
			return edit{}, refuse(BootLayoutLost, from)
		}
		return edit{
			args:    []string{command, first, second},
			touched: func(name string) bool { return around(second)(name) || moves && inside(first)(name) },
			check: func(_ string, now *Image) (int, error) {
				for name, node := range old.Nodes {
					if !inside(first)(name) || node.Type == typeCatalog {
						continue
					}
					copied, found := now.Nodes[second+strings.TrimPrefix(name, first)]
					if !found || !sameEntry(node, copied, old.bootFile(name)) {
						return 0, broken("the new entry differs: " + name)
					}
				}
				if moves {
					return 0, now.absent(first)
				}
				return 0, nil
			},
		}, nil
	})
}

// MakeFolder adds an empty folder.
func (c Client) MakeFolder(ctx context.Context, call provider.Call, image, wanted string, target Target) (Written, error) {
	return c.insert(ctx, call, image, wanted, target, Node{Type: typeFolder}, func(name string) []string { return list("-mkdir", name) })
}

// Link adds a symbolic link.
func (c Client) Link(ctx context.Context, call provider.Call, image, text, wanted string, target Target) (Written, error) {
	if text == "" || strings.ContainsRune(text, 0) {
		return Written{}, refuse(BadValue, text)
	}
	return c.insert(ctx, call, image, wanted, target, Node{Type: typeLink, Target: text}, func(name string) []string { return []string{"-lns", text, name} })
}

func (c Client) insert(ctx context.Context, call provider.Call, image, wanted string, target Target, want Node, args func(string) []string) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		name, err := entryPath(wanted)
		if err != nil {
			return edit{}, err
		}
		if err := old.vacant(name); err != nil {
			return edit{}, err
		}
		return edit{args: args(name), touched: around(name), check: func(_ string, now *Image) (int, error) {
			if got := now.Nodes[name]; got.Type != want.Type || got.Target != want.Target {
				return 0, broken("the new entry differs")
			}
			return 0, nil
		}}, nil
	})
}

// Hide leaves the name of an entry out of each folder. The image still stores its content.
func (c Client) Hide(ctx context.Context, call provider.Call, image, wanted string, target Target) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		name, _, err := old.find(wanted)
		if err != nil {
			return edit{}, err
		}
		if name == "/" {
			return edit{}, refuse(BadEntry, wanted)
		}
		if old.catalog(name) || old.boots(name) {
			return edit{}, refuse(BootLayoutLost, wanted)
		}
		return edit{
			args: list("-hide", "on", name), touched: inside(name),
			check: func(_ string, now *Image) (int, error) { return 0, now.absent(name) },
		}, nil
	})
}
