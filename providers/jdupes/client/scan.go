// Package client runs jdupes on local folders.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Client struct {
	Manifest []byte
	Folder   string
}
type Failure struct{ Outcome contract.Outcome }

func (f *Failure) Error() string { return "jdupes invocation failed" }

var (
	ErrInput  = errors.New("invalid folder or database")
	errResult = errors.New("invalid jdupes output")
)

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: "jdupes", Manifest: c.Manifest, Args: args, Env: map[string]string{"LC_ALL": "C"}, OutputLimit: 32 << 20}
}

func (c Client) Check(ctx context.Context, call provider.Call) error {
	if _, bad := wrap.Check(ctx, call, c.program()); bad != nil {
		return &Failure{*bad}
	}
	info, err := os.Stat(c.Folder)
	if err != nil || !info.IsDir() {
		return ErrInput
	}
	return nil
}

func (c Client) run(ctx context.Context, call provider.Call, options ...string) (wrap.Ended, error) {
	args := append([]string{"-q"}, options...)
	args = append(args, "--", platform.FileArg(c.Folder))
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

const empty = "No duplicates found.\n"

func (c Client) Scan(ctx context.Context, call provider.Call) (Matches, error) {
	options := []string{"-j"}
	if call.Flags["recursive"] == "true" {
		options = append(options, "-r")
	}
	end, err := c.run(ctx, call, options...)
	if err != nil {
		return Matches{}, err
	}
	if len(end.Stderr) > 0 {
		return Matches{}, errResult
	}
	return decode(end.Stdout)
}

func decode(raw []byte) (Matches, error) {
	m := Matches{Groups: [][]string{}}
	if string(raw) == empty {
		return m, nil
	}
	var doc struct {
		ExitStatus *int
		MatchSets  []struct {
			FileSize *int64
			FileList []struct{ FilePath string }
		}
	}
	if !utf8.Valid(raw) || json.Unmarshal(raw, &doc) != nil || doc.ExitStatus == nil || *doc.ExitStatus != 0 || doc.MatchSets == nil {
		return Matches{}, errResult
	}
	seen := map[string]bool{}
	for _, set := range doc.MatchSets {
		n := len(set.FileList) - 1
		if n < 1 || set.FileSize == nil || *set.FileSize <= 0 || *set.FileSize > (math.MaxInt64-m.Bytes)/int64(n) {
			return Matches{}, errResult
		}
		group := []string{}
		for _, file := range set.FileList {
			path := file.FilePath
			if path == "" || seen[path] || strings.ContainsRune(path, 0) {
				return Matches{}, errResult
			}
			seen[path] = true
			group = append(group, path)
		}
		m.Groups = append(m.Groups, group)
		m.Duplicates += n
		m.Bytes += int64(n) * *set.FileSize
	}
	return m, nil
}

func (c Client) Unique(ctx context.Context, call provider.Call) ([]string, error) {
	end, err := c.run(ctx, call, "-u", "-0")
	if err != nil {
		return nil, err
	}
	// See intake.toml, the -qu0 experiments.
	if string(end.Stderr) == "No unique files found.\n" && len(end.Stdout) == 0 {
		return []string{}, nil
	}
	if len(end.Stderr) > 0 {
		return nil, errResult
	}
	if string(end.Stdout) == empty {
		return []string{}, nil
	}
	body, ok := bytes.CutSuffix(end.Stdout, []byte{0, '\n'})
	if !ok || !utf8.Valid(body) {
		return nil, errResult
	}
	paths := strings.Split(string(body), "\x00")
	for _, path := range paths {
		if path == "" {
			return nil, errResult
		}
	}
	return paths, nil
}
