package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Failure struct{ Outcome contract.Outcome }

func (f *Failure) Error() string { return "vdirsyncer failed" }

type Client struct{ Manifest []byte }

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: "vdirsyncer", Manifest: c.Manifest, Args: args, Timeout: 60 * time.Second, Env: map[string]string{"LC_ALL": "C", "VDIRSYNCER_CONFIG": ""}}
}

func (c Client) Run(ctx context.Context, call provider.Call, verb, input, output string) (Pair, error) {
	if _, problem := wrap.Check(ctx, call, c.program()); problem != nil {
		return Pair{}, &Failure{*problem}
	}
	pair, err := Inspect(input)
	if err != nil {
		return Pair{}, err
	}
	if verb == "showconfig" {
		return pair, c.execute(ctx, call, verb, pair)
	}
	dest, err := destination(pair.Root, output)
	if err != nil || call.Flags["dry-run"] == "true" {
		return pair, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".vdirsyncer-")
	if err != nil {
		return Pair{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	stage := filepath.Join(tmp, "pair")
	if err = os.CopyFS(stage, os.DirFS(pair.Root)); err != nil {
		return Pair{}, err
	}
	if err = os.Chmod(stage, 0o700); err != nil {
		return Pair{}, err
	}
	if err = os.MkdirAll(filepath.Join(stage, "status"), 0o700); err != nil {
		return Pair{}, err
	}
	copyPair, err := Inspect(stage)
	if err != nil {
		return Pair{}, err
	}
	// Require fresh discovery evidence even when the input was a previous result.
	if err = os.Remove(filepath.Join(stage, "status/demo.collections")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Pair{}, err
	}
	if err = c.execute(ctx, call, verb, copyPair); err != nil {
		return Pair{}, err
	}
	result, err := Inspect(stage)
	if err != nil || (verb == "sync" && result.Left != result.Right) {
		return Pair{}, ErrResult
	}
	if err = ctx.Err(); err != nil {
		return Pair{}, err
	}
	if err = publishDir(stage, dest); err != nil {
		if errors.Is(err, os.ErrExist) {
			return Pair{}, ErrOutput
		}
		return Pair{}, err
	}
	result.Root = dest
	return result, nil
}

func (c Client) execute(ctx context.Context, call provider.Call, verb string, p Pair) error {
	tmp, err := os.MkdirTemp("", "vdirsyncer-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	cfg := filepath.Join(tmp, "config")
	if err = os.WriteFile(cfg, p.config(), 0o600); err != nil {
		return err
	}
	run := func(args ...string) ([]byte, error) {
		end, problem := wrap.Exec(ctx, call, c.program(append([]string{"-c", cfg}, args...)...))
		if problem != nil {
			return nil, &Failure{*problem}
		}
		if end.Exit != 0 {
			return nil, ErrResult
		}
		return end.Stdout, nil
	}
	if verb == "showconfig" {
		data, err := run(verb)
		if err != nil {
			return err
		}
		return p.verifyConfig(data)
	}
	if _, err = run("discover", "--list", "demo"); err != nil {
		return err
	}
	if !p.validCache() {
		return ErrResult
	}
	if verb == "discover" {
		return nil
	}
	if _, err = run(verb, "demo"); err != nil {
		return err
	}
	if verb == "sync" {
		data, err := os.ReadFile(filepath.Join(p.Root, "status/demo.items"))
		if err != nil || len(data) < 512 || !bytes.HasPrefix(data, []byte("SQLite format 3\x00")) {
			return ErrResult
		}
	} else {
		data, err := os.ReadFile(filepath.Join(p.Root, "status/demo.metadata"))
		var meta map[string]string
		if err != nil || json.Unmarshal(data, &meta) != nil || meta == nil || !p.matchesMetadata(meta) {
			return ErrResult
		}
	}
	return nil
}

func (p Pair) config() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "[general]\nstatus_path = %q\n[pair demo]\na = \"left\"\nb = \"right\"\ncollections = null\nmetadata = [\"displayname\", \"color\", \"description\"]\n", filepath.Join(p.Root, "status"))
	for _, side := range []string{"left", "right"} {
		fmt.Fprintf(&b, "[storage %s]\ntype = \"filesystem\"\npath = %q\nfileext = %q\n", side, filepath.Join(p.Root, side)+"/", p.Extension)
	}
	return b.Bytes()
}

func (p Pair) verifyConfig(data []byte) error {
	var result struct{ Storages []map[string]string }
	if json.Unmarshal(data, &result) != nil || len(result.Storages) != 2 {
		return ErrResult
	}
	for i, side := range []string{"left", "right"} {
		s := result.Storages[i]
		if s["instance_name"] != side || s["type"] != "filesystem" || s["fileext"] != p.Extension || s["path"] != filepath.Join(p.Root, side)+"/" {
			return ErrResult
		}
	}
	return nil
}

func (p Pair) validCache() bool {
	data, err := os.ReadFile(filepath.Join(p.Root, "status/demo.collections"))
	var cache struct {
		Collections []json.RawMessage
		Key         string `json:"cache_key"`
	}
	if err != nil || json.Unmarshal(data, &cache) != nil || len(cache.Collections) != 1 || cache.Key == "" {
		return false
	}
	var compact bytes.Buffer
	return json.Compact(&compact, cache.Collections[0]) == nil && compact.String() == `[null,[{"collection":null},{"collection":null}]]`
}

func (p Pair) matchesMetadata(meta map[string]string) bool {
	for _, key := range []string{"displayname", "color", "description"} {
		want, present := meta[key]
		for _, side := range []string{"left", "right"} {
			data, err := os.ReadFile(filepath.Join(p.Root, side, key))
			if errors.Is(err, os.ErrNotExist) || (err == nil && string(data) == "None") {
				if present {
					return false
				}
				continue
			}
			if err != nil || !present || strings.TrimSpace(string(data)) != want {
				return false
			}
		}
	}
	return true
}
