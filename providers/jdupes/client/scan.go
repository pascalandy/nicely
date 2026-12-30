// Package client runs jdupes on local folders.
package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Client struct {
	Manifest   []byte
	Folders    []string
	Recursive  bool
	Options    []string
	MinSize    int64
	Extensions []string
	Seed       []byte
	Files      map[string]os.FileInfo
}
type Failure struct{ Outcome contract.Outcome }

func (f *Failure) Error() string { return "jdupes invocation failed" }

var (
	ErrLinked    = errors.New("multiple links to destination")
	ErrDevice    = errors.New("different devices")
	ErrMinimum   = errors.New("invalid minimum size")
	ErrExtension = errors.New("invalid extension")
	ErrInput     = errors.New("invalid folder or database")
	ErrEmpty     = errors.New("nothing to index")
	ErrName      = errors.New("unsupported line break")
	ErrAccess    = errors.New("unreadable folder")
	errResult    = errors.New("invalid jdupes output")
)

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: "jdupes", Manifest: c.Manifest, Args: args, Env: map[string]string{"LC_ALL": "C"}, OutputLimit: 64 << 20}
}

func (c Client) run(ctx context.Context, call provider.Call, options ...string) (wrap.Ended, error) {
	args := append([]string{"-q"}, options...)
	args = append(args, c.Options...)
	if c.Recursive {
		args = append(args, "-r")
	}
	args = append(args, "--")
	for _, folder := range c.Folders {
		args = append(args, platform.FileArg(folder))
	}
	end, bad := wrap.Exec(ctx, call, c.program(args...))
	if bad != nil {
		return end, &Failure{*bad}
	}
	if end.Exit != 0 {
		return end, errResult
	}
	return end, nil
}

type Matches struct {
	Groups     [][]string
	Duplicates int
	Bytes      int64
}

type identity struct {
	dev any
	ino uint64
}

func key(info os.FileInfo) identity {
	s := info.Sys().(*syscall.Stat_t)
	return identity{s.Dev, s.Ino}
}

// Keep raw path bytes until the presentation boundary.
func DisplayPath(path string) string {
	if !utf8.ValidString(path) || strings.HasPrefix(path, "base64:") {
		return "base64:" + base64.StdEncoding.EncodeToString([]byte(path))
	}
	return path
}

func (c Client) read(ctx context.Context, call provider.Call, opts ...string) ([]byte, error) {
	if c.Seed != nil {
		dir, err := os.MkdirTemp("", "ncly-jdupes-")
		if err != nil {
			return nil, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path := dir + "/cache"
		if err := os.WriteFile(path, c.Seed, 0o600); err != nil {
			return nil, err
		}
		opts = append(opts, "-y", path)
	}
	end, err := c.run(ctx, call, opts...)
	if err != nil {
		return nil, err
	}
	// See intake.toml for -qu0 and hash database diagnostics.
	diag := string(end.Stderr)
	if c.Seed != nil {
		diag = strings.TrimPrefix(diag, "notice: hashdb is experimental. Report issues to jody@jodybruchon.com\n")
	}
	if diag == "No unique files found.\n" && len(end.Stdout) == 0 && opts[0] == "-u" {
		return nil, nil
	}
	if diag != "" {
		return nil, errResult
	}
	// jdupes -qu0 prints "No duplicates found.\n" when no eligible files remain (empty folder, 0-byte only, or filtered out).
	if string(end.Stdout) == "No duplicates found.\n" && (opts[0] != "-u" || !c.hasEligibleFiles()) {
		return nil, nil
	}
	body, ok := bytes.CutSuffix(end.Stdout, []byte{0, '\n'})
	if !ok || len(body) == 0 {
		return nil, errResult
	}
	return body, nil
}

func (c Client) Scan(ctx context.Context, call provider.Call) (Matches, error) {
	m := Matches{Groups: [][]string{}}
	opts := []string{"-0"}
	split := call.Path == "jdupes split"
	if split {
		opts = append(opts, "-H")
	}
	body, err := c.read(ctx, call, opts...)
	if err != nil || body == nil {
		return m, err
	}
	seen := map[string]bool{}
	// A final unmatched file can leave a trailing group separator.
	body = bytes.TrimSuffix(body, []byte{0})
	for _, raw := range strings.Split(string(body), "\x00\x00") {
		names := strings.Split(raw, "\x00")
		if len(names) < 2 {
			return m, errResult
		}
		byFile := map[identity][]string{}
		var size int64
		var distinct []string
		for _, path := range names {
			if c.Files[path] == nil && c.Files["./"+path] != nil {
				path = "./" + path
			}
			info, ok := c.Files[path]
			if !ok || seen[path] || size != 0 && info.Size() != size {
				return m, errResult
			}
			seen[path] = true
			size = info.Size()
			id := key(info)
			if len(byFile[id]) == 0 {
				distinct = append(distinct, path)
			}
			byFile[id] = append(byFile[id], path)
		}
		if split {
			for _, first := range distinct {
				if err := m.add(byFile[key(c.Files[first])], size); err != nil {
					return m, err
				}
			}
		} else if err := m.add(distinct, size); err != nil {
			return m, err
		}
	}
	return m, nil
}

func (m *Matches) add(paths []string, size int64) error {
	n := len(paths) - 1
	if n < 1 {
		return nil
	}
	if size <= 0 || size > (math.MaxInt64-m.Bytes)/int64(n) {
		return errResult
	}
	m.Groups = append(m.Groups, paths)
	m.Duplicates += n
	m.Bytes += int64(n) * size
	return nil
}

func (c Client) Unique(ctx context.Context, call provider.Call) ([]string, error) {
	body, err := c.read(ctx, call, "-u", "-0")
	paths := []string{}
	if err != nil || body == nil {
		return paths, err
	}
	seen := map[identity]bool{}
	checkedLinks := false
	for _, path := range strings.Split(string(body), "\x00") {
		if c.Files[path] == nil && c.Files["./"+path] != nil {
			path = "./" + path
		}
		info, ok := c.Files[path]
		if !ok {
			return nil, errResult
		}
		id := key(info)
		// -u can list an alias of a file matched under another name.
		if !checkedLinks && info.Sys().(*syscall.Stat_t).Nlink > 1 {
			m, err := c.Scan(ctx, call)
			if err != nil {
				return nil, err
			}
			for _, group := range m.Groups {
				for _, name := range group {
					seen[key(c.Files[name])] = true
				}
			}
			checkedLinks = true
		}
		if !seen[id] {
			paths = append(paths, DisplayPath(path))
			seen[id] = true
		}
	}
	return paths, nil
}

func (c Client) hasEligibleFiles() bool {
	for path, info := range c.Files {
		if c.MinSize > 0 && info.Size() < c.MinSize {
			continue
		}
		if len(c.Extensions) > 0 && !matchesExtension(path, c.Extensions) {
			continue
		}
		return true
	}
	return false
}

func matchesExtension(path string, exts []string) bool {
	ext := filepath.Ext(path)
	if len(ext) <= 1 {
		return false
	}
	ext = ext[1:]
	for _, want := range exts {
		if asciiEqualFold(ext, want) {
			return true
		}
	}
	return false
}

func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range len(a) {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
