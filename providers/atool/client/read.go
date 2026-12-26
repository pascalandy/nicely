package client

import (
	"bytes"
	"context"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
)

// textLimit bounds what cat returns. A larger member belongs in a file.
const textLimit = 1_000_000

// Listing holds the members of the archives, in their order.
type Listing struct {
	Entries []Entry
	Formats []string
	Totals
}

// List reads the members of each archive.
func (c Client) List(ctx context.Context, call provider.Call, paths []string, formatName string) (Listing, error) {
	res := Listing{Entries: []Entry{}}
	if err := c.Check(ctx, call); err != nil {
		return res, err
	}
	for _, path := range paths {
		a, err := c.open(ctx, call, path, formatName)
		if err != nil {
			return res, err
		}
		entries, err := c.list(ctx, call, a)
		if err != nil {
			return res, err
		}
		for _, e := range entries {
			res.count(e.Kind, e.Size)
		}
		res.Entries, res.Formats = append(res.Entries, entries...), append(res.Formats, a.f.name)
	}
	return res, nil
}

// clipped keeps the first bytes of a stream, and remembers that there were more. It hides the buffer, whose ReadFrom has no limit.
type clipped struct {
	text bytes.Buffer
	over bool
}

func (w *clipped) Write(p []byte) (int, error) {
	if room := textLimit - w.text.Len(); len(p) > room {
		w.over = true
		_, _ = w.text.Write(p[:room])
		return len(p), nil
	}
	return w.text.Write(p)
}

// Cat gives the text of the chosen members, or of the one file of a stream.
func (c Client) Cat(ctx context.Context, call provider.Call, path, formatName string, members []string) (text, from string, err error) {
	if err := c.Check(ctx, call); err != nil {
		return "", "", err
	}
	a, err := c.open(ctx, call, path, formatName)
	if err != nil {
		return "", "", err
	}
	if a.f.noCat {
		return "", "", unsupported("no_cat", path)
	}
	args := []string{"--quiet", "--cat", "--format=" + a.f.name, "--", a.abs}
	if a.f.stream() && len(members) > 0 {
		return "", "", unsupported("no_members", path)
	}
	if !a.f.stream() {
		if len(members) == 0 {
			return "", "", invalid("member", "name one member or more")
		}
		pick, err := c.choose(ctx, call, a, members)
		if err != nil {
			return "", "", err
		}
		if pick.link != "" {
			// atool prints nothing for it, or its target, and exits 0.
			return "", "", noContent(path, pick.link)
		}
		args = append(args, pick.args...)
	}
	var out clipped
	if _, err := c.run(ctx, call, path, &out, args...); err != nil {
		return "", "", err
	}
	if out.over {
		return "", "", fail(CodeNotPrintable, "too_long", path)
	}
	if !utf8.Valid(out.text.Bytes()) || bytes.IndexByte(out.text.Bytes(), 0) >= 0 {
		return "", "", fail(CodeNotPrintable, "not_text", path)
	}
	return out.text.String(), a.f.name, nil
}
