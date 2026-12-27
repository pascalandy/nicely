package client

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// EntryRequest describes one file of an archive to save at a path.
type EntryRequest struct {
	Archive, Name, Path string
	Force, DryRun       bool
}

// Saved says what Entry wrote, or would write in a dry run.
type Saved struct {
	Entry     Entry
	Format    string
	Bytes     int64
	Overwrite bool
}

// Entry writes the content that p prints to one new file.
func (c *Client) Entry(req EntryRequest) (Saved, error) {
	name := req.Name
	if name == "" || strings.HasSuffix(name, "/") {
		return Saved{}, usage("entry", name)
	}
	l, _, err := c.list(req.Archive, nil, []string{name}, false)
	if err != nil {
		return Saved{}, err
	}
	found := slices.DeleteFunc(l.Entries, func(e Entry) bool { return e.Kind == KindFolder })
	exact := slices.ContainsFunc(found, func(e Entry) bool { return e.Path == name })
	switch {
	case len(found) == 0 || !exact && !strings.ContainsAny(name, "*?"):
		return Saved{}, fail(CodeEntryNotFound, name)
	case len(found) > 1:
		// p joins the content of all files that match, without a mark between them.
		return Saved{}, usage("ambiguous", name)
	case found[0].Kind == KindLink || found[0].Size == 0:
		return Saved{}, fail(CodeEmptyEntry, name)
	case found[0].Encrypted && c.password == "":
		return Saved{}, fail(CodePasswordRequired, req.Archive)
	}
	l.Entries = found
	if err := l.checkSizes(req.Archive); err != nil {
		return Saved{}, err
	}
	for _, path := range append([]string{c.secret, req.Archive}, l.Volumes...) {
		if err := platform.CheckDistinctPaths(path, req.Path); err != nil {
			return Saved{}, outputError(req.Path, err)
		}
	}
	out := platform.FileOutput{Path: req.Path, Replace: req.Force}
	_, stat := os.Lstat(req.Path)
	done := Saved{Entry: found[0], Format: l.Format, Overwrite: stat == nil}
	if err := out.Check(); err != nil || req.DryRun {
		if err != nil {
			err = outputError(req.Path, err)
		}
		return done, err
	}
	if req.Force && c.entryBefore != nil && c.entryBefore() != nil {
		return Saved{}, fail(CodeOutputConflict, req.Path)
	}
	sum := sha256.New()
	done.Bytes, err = out.Publish(func(stage string) error {
		f, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		r, err := c.run(io.MultiWriter(f, sum), "p", []string{"-idq", "-ver"}, req.Archive, name)
		if closed := f.Close(); err == nil {
			err = closed
		}
		if err == nil && r.exit != 0 {
			err = c.mapFailure(req.Archive, r)
		}
		return err
	}, func(r io.Reader) error {
		copied := sha256.New()
		n, err := io.Copy(copied, r)
		if err == nil && n != found[0].Size {
			err = fail(CodeInvalidArchive, req.Archive) // unrar does not compare the declared size.
		}
		if err == nil && !bytes.Equal(copied.Sum(nil), sum.Sum(nil)) {
			err = broken("copy of the output")
		}
		return err
	})
	if err != nil {
		return done, outputError(req.Path, err)
	}
	return done, nil
}
