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
)

type Database struct {
	Client
	Input  string
	Output platform.FileOutput
	Backup bool
	seed   []byte
}

var (
	header = regexp.MustCompile(`^jdupes hashdb:2,[0-9]+,[0-9a-f]+$`)
	record = regexp.MustCompile(`^2,(?:[0-9a-f]{16},){5}(.+)$`)
)

// Accept only full hashes for direct children of this scan folder.
// Cleanup consults paths stored in the database, so check them before launch.
func (d Database) entries(data []byte) (int, error) {
	lines := strings.Split(string(data), "\n")
	if len(lines) < 3 || !header.MatchString(lines[0]) || lines[len(lines)-1] != "" {
		return 0, errResult
	}
	seen := map[string]bool{}
	prefix := strings.TrimRight(platform.FileArg(d.Folder), "/") + "/"
	for _, line := range lines[1 : len(lines)-1] {
		fields := record.FindStringSubmatch(line)
		if fields == nil || !strings.HasPrefix(fields[1], prefix) {
			return 0, errResult
		}
		name := fields[1][len(prefix):]
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00\r") || seen[name] {
			return 0, errResult
		}
		seen[name] = true
	}
	return len(seen), nil
}

func (d *Database) Prepare() error {
	dir, _ := filepath.Split(d.Output.Path)
	if dir == "" {
		dir = "."
	}
	if platform.CheckDistinctPaths(d.Folder, dir) != nil {
		return ErrInput
	}
	if d.Input != "" {
		if platform.CheckRegularInput(d.Input) != nil || platform.CheckDistinctPaths(d.Input, d.Output.Path) != nil {
			return ErrInput
		}
		data, err := os.ReadFile(d.Input)
		if err != nil {
			return ErrInput
		}
		if _, err = d.entries(data); err != nil {
			return ErrInput
		}
		d.seed = data
	}
	return d.Output.Check()
}

func (d Database) Publish(ctx context.Context, call provider.Call) (int, error) {
	count := 0
	produce := func(path string) error {
		active := path
		if d.Backup {
			active = path + ".active"
		}
		args := []string{"-Y", "-y", active}
		if d.seed != nil {
			if err := os.WriteFile(active, d.seed, 0o600); err != nil {
				return err
			}
			args = append(args, "-b", "cleanup")
			if d.Backup {
				args = append(args, "-b", "backup="+path)
			}
		}
		end, err := d.run(ctx, call, args...)
		if err != nil {
			return err
		}
		// See sources/database.txt and the -qY experiment in intake.toml.
		for _, line := range strings.Split(strings.TrimSpace(string(end.Stderr)), "\n") {
			if !strings.HasPrefix(line, "notice: hashdb is experimental.") && !strings.HasPrefix(line, "notice: new hash database '") && !strings.HasPrefix(line, "hashdb: backed up '") {
				return errResult
			}
		}
		return nil
	}
	verify := func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if d.Backup && !bytes.Equal(data, d.seed) {
			return errResult
		}
		count, err = d.entries(data)
		return err
	}
	_, err := d.Output.Publish(produce, verify)
	return count, err
}
