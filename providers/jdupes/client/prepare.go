package client

import (
	"context"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"golang.org/x/sys/unix"
)

func (c *Client) Check(ctx context.Context, call provider.Call) error {
	if _, bad := wrap.Check(ctx, call, c.program()); bad != nil {
		return &Failure{*bad}
	}
	c.Recursive = call.Flags["recursive"] == "true"
	c.Files = map[string]os.FileInfo{}
	if len(c.Folders) == 0 {
		return ErrInput
	}
	if size, ok := call.Flags["min-size"]; ok {
		n, err := strconv.ParseInt(size, 10, 64)
		if err != nil || n <= 0 {
			return ErrMinimum
		}
		c.MinSize = n
		c.Options = append(c.Options, "-X", "size+=:"+strconv.FormatInt(n, 10))
	}
	if ext, ok := call.Flags["extension"]; ok {
		if !validExtensions(ext) {
			return ErrExtension
		}
		c.Extensions = strings.Split(ext, ",")
		c.Options = append(c.Options, "-X", "onlyext:"+ext)
	}
	if call.Flags["one-file-system"] == "true" {
		c.Options = append(c.Options, "-1")
	}
	seen := map[identity]bool{}
	folders := c.Folders[:0]
	for _, folder := range c.Folders {
		if folder == "" {
			return ErrInput
		}
		folder = strings.TrimRight(folder, "/")
		if folder == "" {
			folder = "/"
		}

		info, err := os.Stat(folder)
		if err != nil || !info.IsDir() {
			return ErrInput
		}
		id := key(info)
		if seen[id] {
			continue
		}
		seen[id] = true
		folders = append(folders, folder)
		if err = c.collect(ctx, platform.FileArg(folder)); err != nil {
			return err
		}
	}
	c.Folders = folders
	if db, supplied := call.Flags["database"]; supplied {
		data, err := c.load(db)
		if err != nil {
			return err
		}
		c.Seed = data
	}
	return nil
}

func (c Client) collect(ctx context.Context, dir string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if unix.Access(dir, unix.R_OK|unix.X_OK) != nil {
		return ErrAccess
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ErrAccess
	}
	for _, entry := range entries {
		path := strings.TrimRight(dir, "/") + "/" + entry.Name()
		if entry.IsDir() && c.Recursive {
			if err := c.collect(ctx, path); err != nil {
				return err
			}
		} else if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return ErrAccess
			}
			if info.Mode().IsRegular() && info.Size() > 0 {
				if unix.Access(path, unix.R_OK) != nil {
					return ErrAccess
				}
				c.Files[path] = info
			}
		}
	}
	return nil
}

func (c Client) load(path string) ([]byte, error) {
	if platform.CheckRegularInput(path) != nil {
		return nil, ErrInput
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, ErrInput
	}
	if _, err = c.entries(data, false); err != nil {
		return nil, ErrInput
	}
	return data, nil
}

func validExtensions(ext string) bool {
	if ext == "" || strings.ContainsAny(ext, "./:") {
		return false
	}
	for _, part := range strings.Split(ext, ",") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if unicode.IsSpace(r) || unicode.IsControl(r) {
				return false
			}
		}
	}
	return true
}
