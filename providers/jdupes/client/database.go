package client

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"golang.org/x/sys/unix"
)

type Database struct {
	Client
	Input  string
	Output platform.FileOutput
	Backup *platform.FileOutput
}

var (
	// Default jdupes uses algorithm 0 (xxHash64 v2) and rejects other algorithm IDs on load.
	header = regexp.MustCompile(`^jdupes hashdb:2,0,[0-9a-f]+$`)
	record = regexp.MustCompile(`^2,(?:[0-9a-f]{16},){5}(.+)$`)
)

// Stale entries may name missing children. Reject traversal before cleanup.
func (c Client) validEntry(path string) bool {
	for _, folder := range c.Folders {
		prefix := strings.TrimRight(platform.FileArg(folder), "/") + "/"
		name, ok := strings.CutPrefix(path, prefix)
		if !ok || !filepath.IsLocal(name) || strings.ContainsAny(name, "\x00\r") {
			continue
		}
		if filepath.Clean(name) != name || name == "." {
			continue
		}
		if !c.Recursive && strings.Contains(name, "/") {
			continue
		}
		return true
	}
	return false
}

func (c Client) entries(data []byte, complete bool) (int, error) {
	lines := strings.Split(string(data), "\n")
	if len(lines) < 3 || !header.MatchString(lines[0]) || lines[len(lines)-1] != "" {
		return 0, errResult
	}
	seen := map[string]bool{}
	for _, line := range lines[1 : len(lines)-1] {
		fields := record.FindStringSubmatch(line)
		if fields == nil {
			return 0, errResult
		}
		path := fields[1]
		// jdupes can strip one leading ./ from the first record.
		if !c.validEntry(path) && !filepath.IsAbs(path) {
			path = "./" + path
		}
		if !c.validEntry(path) || seen[path] {
			return 0, errResult
		}
		if complete && c.Files[path] == nil {
			return 0, errResult
		}
		seen[path] = true
	}
	if complete && len(seen) != len(c.Files) {
		return 0, errResult
	}
	return len(seen), nil
}

// Resolve each parent through the filesystem, preserving symlink/.. semantics.
func (c Client) outside(path string) bool {
	dir, _ := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	current, err := os.Stat(dir)
	if err != nil || !current.IsDir() || unix.Access(dir, unix.W_OK|unix.X_OK) != nil {
		return false
	}
	for {
		for _, folder := range c.Folders {
			root, err := os.Stat(folder)
			if err != nil || os.SameFile(root, current) {
				return false
			}
		}
		dir += "/.."
		parent, err := os.Stat(dir)
		if err != nil {
			return false
		}
		if os.SameFile(parent, current) {
			return true
		}
		current = parent
	}
}

func (d *Database) Prepare() error {
	if len(d.Files) == 0 {
		return ErrEmpty
	}
	for path := range d.Files {
		if strings.ContainsAny(path, "\r\n") {
			return ErrName
		}
	}
	if d.Input != "" {
		data, err := d.load(d.Input)
		if err != nil {
			return err
		}
		d.Seed = data
	}
	outputs := []string{d.Output.Path}
	if d.Backup != nil {
		if platform.CheckDistinctPaths(d.Output.Path, d.Backup.Path) != nil {
			return ErrInput
		}
		outputs = append(outputs, d.Backup.Path)
	}
	for _, out := range outputs {
		if !d.outside(out) || platform.CheckDistinctPaths(d.Input, out) != nil {
			return ErrInput
		}
		if existing, err := os.Stat(out); err == nil {
			for _, info := range d.Files {
				if os.SameFile(info, existing) {
					return ErrInput
				}
			}
		}
	}
	return nil
}

func (d Database) Publish(ctx context.Context, call provider.Call) (int, error) {
	count := 0
	produce := func(path string) error {
		args := []string{"-Y", "-y", path}
		if d.Seed != nil {
			if err := os.WriteFile(path, d.Seed, 0o600); err != nil {
				return err
			}
			args = append(args, "-b", "cleanup")
			if d.Backup != nil {
				args = append(args, "-b", "backup="+path+".prior")
			}
		}
		end, err := d.run(ctx, call, args...)
		if err != nil {
			return err
		}
		// See sources/database.txt and the -qY experiment in intake.toml.
		if diag := strings.TrimSpace(string(end.Stderr)); diag != "" {
			for _, line := range strings.Split(diag, "\n") {
				if !strings.HasPrefix(line, "notice: hashdb is experimental.") && !strings.HasPrefix(line, "notice: new hash database '") && !strings.HasPrefix(line, "hashdb: backed up '") {
					return errResult
				}
			}
		}
		return nil
	}
	verify := func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		count, err = d.entries(data, true)
		if err != nil || d.Backup == nil {
			return err
		}
		// Save the exact original even if jdupes did not rewrite an unchanged cache.
		_, err = d.Backup.Publish(func(path string) error { return os.WriteFile(path, d.Seed, 0o600) }, func(r io.Reader) error {
			copy, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(copy, d.Seed) {
				return errResult
			}
			return nil
		})
		return err
	}
	_, err := d.Output.Publish(produce, verify)
	return count, err
}
