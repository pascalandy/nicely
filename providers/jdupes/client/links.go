package client

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"golang.org/x/sys/unix"
)

// Changes binds the scan to the file identities and contents seen before confirmation.
type Changes struct {
	Matches
	Action     string
	signatures map[string][32]byte
}

func same(path string, info os.FileInfo) bool {
	now, err := os.Lstat(path)
	// fileidentity: Creating a hard link changes the source change time. We verify the content digest separately.
	return err == nil && now.Mode().IsRegular() && os.SameFile(now, info) && now.Mode() == info.Mode() && now.Size() == info.Size() && now.ModTime().Equal(info.ModTime())
}

func (c Client) digest(path string) ([32]byte, error) {
	var sum [32]byte
	info := c.Files[path]
	if info == nil || !same(path, info) {
		return sum, errResult
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return sum, err
	}
	defer func() { _ = f.Close() }()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(actual, info) {
		return sum, errResult
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil || n != info.Size() || !same(path, info) {
		return sum, errResult
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func parent(path string) string {
	dir, _ := filepath.Split(path)
	if dir == "" {
		return "."
	}
	return dir
}

// jdupes can report just one name for an inode, even when other names are outside the scan.
func singleTarget(path string, expected os.FileInfo) error {
	info, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, expected) {
		return errResult
	}
	if info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return ErrLinked
	}
	return nil
}

func (c Client) Plan(ctx context.Context, m Matches, action string) (Changes, error) {
	p := Changes{Matches: m, Action: action, signatures: map[string][32]byte{}}
	for _, group := range m.Groups {
		for i, path := range group {
			if ctx.Err() != nil {
				return p, ctx.Err()
			}
			if action == "dedupe" && strings.ContainsAny(path, "\r\n") {
				return p, ErrName
			}
			if i > 0 && action != "dedupe" && unix.Access(parent(path), unix.W_OK|unix.X_OK) != nil {
				return p, ErrAccess
			}
			if action == "hardlink" && key(c.Files[path]).dev != key(c.Files[group[0]]).dev {
				return p, ErrDevice
			}
			if action == "hardlink" && i > 0 {
				if err := singleTarget(path, c.Files[path]); err != nil {
					return p, err
				}
			}
			sum, err := c.digest(path)
			if err != nil || i > 0 && sum != p.signatures[group[0]] {
				return p, errResult
			}
			p.signatures[path] = sum
		}
	}
	return p, nil
}

func (c Client) validate(p Changes, paths ...string) error {
	for _, path := range paths {
		sum, err := c.digest(path)
		if err != nil || sum != p.signatures[path] {
			return errResult
		}
	}
	return nil
}

func (c Client) Apply(ctx context.Context, call provider.Call, p Changes) error {
	// Confirmation can take time. Check all destinations again before the first write.
	if p.Action == "hardlink" {
		for _, group := range p.Groups {
			for _, dst := range group[1:] {
				if err := singleTarget(dst, c.Files[dst]); err != nil {
					return err
				}
			}
		}
	}
	for _, group := range p.Groups {
		if err := c.validate(p, group...); err != nil {
			return err
		}
		if p.Action == "dedupe" {
			continue
		}
		for _, dst := range group[1:] {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err := c.replace(p, group[0], dst); err != nil {
				return err
			}
		}
	}
	if p.Action == "dedupe" {
		return c.Dedupe(ctx, call, p.Matches)
	}
	return nil
}

func (c Client) replace(p Changes, src, dst string) error {
	dir, err := os.MkdirTemp(parent(dst), ".ncly-jdupes-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	tmp := dir + "/replacement"
	switch p.Action {
	case "hardlink":
		err = os.Link(src, tmp)
	case "split":
		err = clone(src, tmp, c.Files[dst], p.signatures[src])
	default:
		return errResult
	}
	if err != nil {
		return err
	}
	if err = c.validate(p, src, dst); err != nil {
		return err
	}
	if p.Action == "hardlink" {
		if !same(tmp, c.Files[src]) {
			return errResult
		}
		if err := singleTarget(dst, c.Files[dst]); err != nil {
			return err
		}
	}
	// stagedreplace: The scan records inodes after probing. Planning compares digests, which are checked again after staging the link.
	if err = os.Rename(tmp, dst); err != nil {
		return err
	}
	info, err := os.Stat(dst)
	if err != nil || os.SameFile(info, c.Files[src]) == (p.Action == "split") {
		return errResult
	}
	return nil
}

func clone(src, path string, info os.FileInfo, want [32]byte) error {
	if err := platform.CheckRegularInput(src); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if err == nil {
		err = out.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = os.Chtimes(path, info.ModTime(), info.ModTime())
	}
	closeErr := out.Close()
	if err != nil || closeErr != nil || string(h.Sum(nil)) != string(want[:]) {
		return errResult
	}
	copyInfo, err := os.Stat(path)
	if err != nil || copyInfo.Mode().Perm() != info.Mode().Perm() || !copyInfo.ModTime().Equal(info.ModTime()) {
		return errResult
	}
	return nil
}
