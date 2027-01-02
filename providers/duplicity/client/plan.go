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
	requestedRepo                                                     string
	Operation, Repository, Source, Output, Value, Pattern, Path, Time string
	Retention, Replace                                                bool
	before                                                            map[string]treeEntry
	repoBefore                                                        map[string]fs.FileInfo
	checkParent                                                       func() bool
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
	original := s
	info, err := os.Stat(s)
	if err != nil || !info.IsDir() {
		return "", ErrInvalid
	}
	// Getwd may preserve a symlink from PWD. Resolve it along with the
	// argument, before cleaning any ".." components across symlinks.
	if !filepath.IsAbs(s) {
		wd, err := os.Getwd()
		if err != nil {
			return "", ErrInvalid
		}
		s = wd + "/" + s
	}
	abs, err := filepath.EvalSymlinks(s)
	// Duplicity parses file URLs, so URL delimiters could redirect the operation.
	if err != nil || strings.ContainsAny(abs, "?#%\r\n\t") {
		return "", ErrInvalid
	}
	// A logical PWD and the process working directory may name the same
	// inode through different mounts. In particular, ".." can then diverge.
	if !sameDirectory(original, abs, info) {
		return "", ErrInvalid
	}
	return abs, nil
}

func sameDirectory(original, resolved string, before fs.FileInfo) bool {
	after, err := os.Stat(resolved)
	if err != nil || !os.SameFile(before, after) {
		return false
	}
	from, err := mountID(original, false)
	if err != nil {
		return false
	}
	to, err := mountID(resolved, false)
	return err == nil && from == to
}

// Compare directory identities because bind mounts and case-insensitive
// filesystems can give the same directory multiple absolute paths.
func checkAncestors(path string, forbidden fs.FileInfo) error {
	for {
		info, err := os.Stat(path)
		if err != nil || os.SameFile(info, forbidden) {
			return ErrInvalid
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil
		}
		path = parent
	}
}

func number(s string) bool {
	n, err := strconv.ParseUint(s, 10, 63)
	return err == nil && n > 0 && n <= 253402300799
}

var stamp = regexp.MustCompile(`[0-9]{8}T[0-9]{6}Z`)

func (p *Plan) validateRepo() error {
	root, err := os.Stat(p.Repository)
	if err != nil || !root.IsDir() {
		return ErrInvalid
	}
	current := map[string]fs.FileInfo{".": root}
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
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return ErrInvalid
		}
		current[name] = info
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
	if p.repoBefore == nil {
		p.repoBefore = current
		return nil
	}
	if len(current) != len(p.repoBefore) {
		return ErrInvalid
	}
	for name, before := range p.repoBefore {
		if now := current[name]; now == nil || !platform.Unchanged(before, now) {
			return ErrInvalid
		}
	}
	return nil
}

func (p Plan) checkRepository() error {
	resolved, err := directory(p.requestedRepo)
	if err != nil || resolved != p.Repository {
		return ErrInvalid
	}
	return p.validateRepo()
}

// Copy from the directory we checked, even if its name changes while copying.
func (p Plan) copyRepository(stage string) error {
	if err := p.checkRepository(); err != nil {
		return err
	}
	root, err := os.OpenRoot(p.Repository)
	if err != nil {
		return ErrInvalid
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(".")
	if err != nil || !platform.Unchanged(p.repoBefore["."], info) {
		return ErrInvalid
	}
	if err := os.CopyFS(stage, root.FS()); err != nil {
		return err
	}
	return p.checkRepository()
}

func Prepare(c provider.Call) (Plan, error) {
	v := strings.TrimPrefix(c.Path, "duplicity ")
	p := Plan{Operation: operations[v], Pattern: c.Flags["exclude"], Path: c.Flags["path"], Time: c.Flags["time"]}
	var err error
	p.requestedRepo = c.Args[0]
	p.Repository, err = directory(p.requestedRepo)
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
	parentInfo, err := os.Stat(dir)
	if err != nil {
		return p, ErrInvalid
	}
	parentMount, err := mountID(dir, true)
	if err != nil {
		return p, ErrInvalid
	}
	var removed directorySet
	p.checkParent = func() bool {
		if removed != nil && !removed.independentParent(parent) {
			return false
		}
		resolved, err := directory(parent)
		if err != nil || resolved != dir {
			return false
		}
		now, err := os.Stat(resolved)
		if err != nil || !os.SameFile(parentInfo, now) {
			return false
		}
		current, err := mountID(resolved, true)
		return err == nil && current == parentMount
	}
	p.Output = filepath.Join(dir, name)
	info, err := os.Lstat(p.Output)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return p, ErrInvalid
	}
	for _, input := range []string{p.Repository, p.Source} {
		if input == "" {
			continue
		}
		inputInfo, statErr := os.Stat(input)
		if statErr != nil || checkAncestors(dir, inputInfo) != nil {
			return p, ErrInvalid
		}
		if info != nil && checkAncestors(input, info) != nil {
			return p, ErrInvalid
		}
	}
	if p.Source != "" && checkSourceParent(p.Source, dir) != nil {
		return p, ErrInvalid
	}
	if info != nil {
		if !p.Retention || info.Mode().Type() != fs.ModeDir {
			return p, ErrOccupied
		}
		snapshot, err := snapshotTree(p.Output)
		if err != nil {
			return p, err
		}
		// A bind mount of just the repository hides its original ancestors.
		// Never park a destination that contains the repository itself.
		repo, err := os.Stat(p.Repository)
		if err != nil {
			return p, ErrInvalid
		}
		removed = directorySet{}
		for _, entry := range snapshot {
			if entry.info.IsDir() && (os.SameFile(entry.info, repo) || !removed.enter(entry.info)) {
				return p, ErrInvalid
			}
		}
		if !removed.independentParent(parent) {
			return p, ErrInvalid
		}
		p.Replace = true
		p.before = snapshot
	}
	return p, nil
}
