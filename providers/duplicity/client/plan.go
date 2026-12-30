// Package client operates on local Duplicity repositories.
package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

var (
	ErrInvalid  = errors.New("invalid backup request")
	ErrOccupied = errors.New("occupied destination")
	errFailed   = errors.New("incomplete duplicity result")
)

type Plan struct {
	Operation, Repository, Source, Output, Value, Pattern, Path, Time string
	Retention, Replace                                                bool
	before                                                            map[string]treeEntry
}

var operations = map[string]string{
	"backup": "backup", "full": "full", "incremental": "incremental",
	"status": "collection-status", "list": "list-current-files", "verify": "verify", "restore": "restore",
	"cleanup": "cleanup", "prune": "remove-all-but-n-full", "trim": "remove-all-inc-of-but-n-full", "expire": "remove-older-than",
}

func directory(s string) (string, error) {
	if strings.Contains(s, "://") || s == "-" {
		return "", ErrInvalid
	}
	info, err := os.Stat(s)
	if err != nil || !info.IsDir() {
		return "", ErrInvalid
	}
	path, err := filepath.EvalSymlinks(s)
	if err != nil {
		return "", ErrInvalid
	}
	abs, err := filepath.Abs(path)
	// Duplicity parses file URLs, so URL delimiters could redirect the operation.
	if err != nil || strings.ContainsAny(abs, "?#%\r\n\t") {
		return "", ErrInvalid
	}
	return abs, nil
}

func overlaps(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	return strings.HasPrefix(a, strings.TrimSuffix(b, "/")+"/") ||
		strings.HasPrefix(b, strings.TrimSuffix(a, "/")+"/")
}

func number(s string) bool {
	n, err := strconv.ParseUint(s, 10, 63)
	return err == nil && n > 0 && n <= 253402300799
}

var stamp = regexp.MustCompile(`[0-9]{8}T[0-9]{6}Z`)

func (p Plan) validateRepo() error {
	entries, err := os.ReadDir(p.Repository)
	if err != nil {
		return ErrInvalid
	}
	if len(entries) == 0 && p.Operation != "full" && p.Operation != "backup" {
		return ErrInvalid
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "duplicity-") || strings.HasSuffix(name, ".gpg") || entry.Type()&os.ModeSymlink != 0 || platform.CheckRegularInput(filepath.Join(p.Repository, name)) != nil {
			return ErrInvalid
		}
		if p.Source != "" && p.Value != "" {
			epoch, _ := strconv.ParseInt(p.Value, 10, 64)
			for _, s := range stamp.FindAllString(name, -1) {
				t, err := time.Parse("20060102T150405Z", s)
				if err != nil || t.Unix() >= epoch {
					return ErrInvalid
				}
			}
		}
	}
	return nil
}

func Prepare(c provider.Call) (Plan, error) {
	v := strings.TrimPrefix(c.Path, "duplicity ")
	p := Plan{Operation: operations[v], Pattern: c.Flags["exclude"], Path: c.Flags["path"], Time: c.Flags["time"]}
	var err error
	p.Repository, err = directory(c.Args[0])
	if err != nil {
		return p, err
	}
	switch v {
	case "backup", "full", "incremental", "verify":
		p.Source, err = directory(c.Args[1])
		if err != nil {
			return p, err
		}
		if v != "verify" {
			p.Value = c.Args[2]
		}
	case "cleanup", "prune", "trim", "expire":
		p.Retention = true
		if v != "cleanup" {
			p.Value = c.Args[1]
		}
	case "restore":
		if (p.Path != "" && (!fs.ValidPath(p.Path) || p.Path == ".")) || (p.Time != "" && !number(p.Time)) {
			return p, ErrInvalid
		}
	}
	if (p.Source != "" && v != "verify" || p.Retention && v != "cleanup") && !number(p.Value) {
		return p, ErrInvalid
	}
	if err = p.validateRepo(); err != nil {
		return p, err
	}
	if v == "status" || v == "list" || v == "verify" {
		return p, nil
	}
	rawOut := c.Args[len(c.Args)-1]
	if rawOut == "" || strings.Contains(rawOut, "://") {
		return p, ErrInvalid
	}
	out := strings.TrimRight(rawOut, "/")
	parent, name := filepath.Split(out)
	if name == "" || name == "-" || name == "." || name == ".." || strings.ContainsAny(name, "?#%\r\n\t") {
		return p, ErrInvalid
	}
	if parent == "" {
		parent = "."
	}
	dir, err := directory(parent)
	if err != nil {
		return p, ErrInvalid
	}
	p.Output = filepath.Join(dir, name)
	for _, input := range []string{p.Repository, p.Source} {
		if overlaps(p.Output, input) {
			return p, ErrInvalid
		}
	}
	info, err := os.Lstat(p.Output)
	if err == nil {
		if !p.Retention || info.Mode().Type() != fs.ModeDir {
			return p, ErrOccupied
		}
		snapshot, err := snapshotTree(p.Output)
		if err != nil {
			return p, err
		}
		p.Replace = true
		p.before = snapshot
	} else if !errors.Is(err, fs.ErrNotExist) {
		return p, ErrInvalid
	}
	return p, nil
}
