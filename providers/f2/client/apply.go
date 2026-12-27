package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

var (
	errInvalid  = errors.New("invalid input")
	errOccupied = errors.New("occupied destination")
	errDrift    = errors.New("unexpected plan or file change")
)

type Change struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Digest    string `json:"sha256"`
	Identity  string `json:"identity,omitempty"`
	info      os.FileInfo
	parent    os.FileInfo
	emptyOnly bool
}

func safe(path string) bool {
	return filepath.IsLocal(path) && filepath.Clean(path) == path && !strings.ContainsAny(path, "\r\n\x00") && utf8.ValidString(path)
}

func folder(path string) (os.FileInfo, error) {
	if !safe(path) {
		return nil, errInvalid
	}
	for d := path; ; d = filepath.Dir(d) {
		info, err := os.Lstat(d)
		if err != nil || !info.IsDir() {
			return nil, errInvalid
		}
		if d == "." {
			break
		}
	}
	return os.Stat(path)
}

func identity(info os.FileInfo) string {
	s := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", s.Dev, s.Ino)
}

// Hash names and contents relative to the root so a directory rename preserves its digest.
func (c Change) digest(ctx context.Context, path string, info os.FileInfo) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if c.emptyOnly && name != path {
			return errDrift
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if info.IsDir() {
			_, _ = fmt.Fprintf(h, "%q:%d:%d:", name[len(path):], fi.Mode(), fi.Size())
		}
		if fi.IsDir() {
			return nil
		}
		if !fi.Mode().IsRegular() {
			return errInvalid
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		actual, err := f.Stat()
		if err != nil || !os.SameFile(actual, fi) {
			return errDrift
		}
		_, err = io.Copy(h, f)
		return err
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func (c *Change) prepare(ctx context.Context) error {
	if !safe(c.From) || !safe(c.To) || c.From == "." || c.To == "." {
		return errInvalid
	}
	if _, err := folder(filepath.Dir(c.From)); err != nil {
		return errInvalid
	}
	info, err := os.Lstat(c.From)
	if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return errInvalid
	}
	parent, err := folder(filepath.Dir(c.To))
	if err != nil || parent.Sys().(*syscall.Stat_t).Dev != info.Sys().(*syscall.Stat_t).Dev {
		return errInvalid
	}
	if _, err = os.Lstat(c.To); err == nil {
		return errOccupied
	} else if !os.IsNotExist(err) {
		return errInvalid
	}
	sum, err := c.digest(ctx, c.From, info)
	if err != nil {
		return err
	}
	if c.emptyOnly && !info.IsDir() {
		return errDrift
	}
	if c.Digest != "" && c.Digest != sum || c.Identity != "" && c.Identity != identity(info) {
		return errInvalid
	}
	c.info, c.parent, c.Digest, c.Identity = info, parent, sum, identity(info)
	return nil
}

func (c Change) matches(ctx context.Context, path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, c.info) {
		return false
	}
	sum, err := c.digest(ctx, path, info)
	return err == nil && sum == c.Digest
}

func (c Change) ready(ctx context.Context) bool {
	parent, err := folder(filepath.Dir(c.To))
	if err != nil || !os.SameFile(parent, c.parent) {
		return false
	}
	_, err = folder(filepath.Dir(c.From))
	if err != nil || !c.matches(ctx, c.From) {
		return false
	}
	_, err = os.Lstat(c.To)
	return os.IsNotExist(err)
}

// Roll back only verified entries, never replacing a concurrent writer.
func apply(ctx context.Context, changes []Change) (err error) {
	for _, c := range changes {
		if !c.ready(ctx) {
			return errDrift
		}
	}
	moved := 0
	defer func() {
		if err == nil {
			return
		}
		for i := moved - 1; i >= 0; i-- {
			c := changes[i]
			if !c.matches(context.WithoutCancel(ctx), c.To) || move(c.To, c.From) != nil {
				err = errDrift
			}
		}
	}()
	for _, c := range changes {
		if !c.ready(ctx) || ctx.Err() != nil {
			return errDrift
		}
		if err = move(c.From, c.To); err != nil {
			return err
		}
		moved++
		if !c.matches(ctx, c.To) {
			return errDrift
		}
		if _, e := os.Lstat(c.From); !os.IsNotExist(e) {
			return errDrift
		}
	}
	return ctx.Err()
}
