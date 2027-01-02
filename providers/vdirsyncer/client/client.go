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

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Client struct{ Manifest []byte }

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: "vdirsyncer", Manifest: c.Manifest, Args: args, Timeout: 60 * time.Second, Env: map[string]string{"LC_ALL": "C", "VDIRSYNCER_CONFIG": ""}}
}

func (c Client) Run(ctx context.Context, call provider.Call, verb, input, output string) (Pair, error) {
	if _, problem := wrap.Check(ctx, call, c.program()); problem != nil {
		return Pair{}, &Failure{*problem}
	}
	pair, err := inspectFor(input, verb)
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
	statusDir := filepath.Join(stage, "status")
	if err = os.MkdirAll(statusDir, 0o700); err != nil {
		return Pair{}, err
	}
	if err = os.Chmod(statusDir, 0o700); err != nil {
		return Pair{}, err
	}
	copyPair, err := inspectFor(stage, verb)
	if err != nil {
		return Pair{}, err
	}
	// Require fresh discovery evidence even when the input was a previous result.
	if err = os.Remove(filepath.Join(statusDir, "demo.collections")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Pair{}, err
	}
	if err = c.execute(ctx, call, verb, copyPair); err != nil {
		return Pair{}, err
	}
	result, err := inspectFor(stage, verb)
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
	run := func(step string, args ...string) ([]byte, error) {
		end, problem := wrap.Exec(ctx, call, c.program(append([]string{"-c", cfg}, args...)...))
		if problem != nil {
			return nil, &Failure{*problem}
		}
		if err := mapProcessResult(step, end.Exit, end.Stderr); err != nil {
			return nil, err
		}
		return end.Stdout, nil
	}
	if verb == "showconfig" {
		data, err := run(verb, verb)
		if err != nil {
			return err
		}
		return p.verifyConfig(data)
	}
	if _, err = run("discover", "discover", "--list", "demo"); err != nil {
		return err
	}
	if !p.validCache() {
		return ErrResult
	}
	if verb == "discover" {
		return nil
	}
	if _, err = run(verb, verb, "demo"); err != nil {
		return err
	}
	if verb == "sync" {
		if !validSQLiteFile(filepath.Join(p.Root, "status/demo.items")) {
			return ErrResult
		}
	} else {
		meta, ok := parseMetadataFile(filepath.Join(p.Root, "status/demo.metadata"))
		if !ok || !p.matchesMetadata(meta) {
			return ErrResult
		}
	}
	return nil
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (p Pair) config() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "[general]\nstatus_path = %s\n[pair demo]\na = \"left\"\nb = \"right\"\ncollections = null\nmetadata = [\"displayname\", \"color\", \"description\"]\n", jsonString(filepath.Join(p.Root, "status")))
	for _, side := range []string{"left", "right"} {
		fmt.Fprintf(&b, "[storage %s]\ntype = \"filesystem\"\npath = %s\nfileext = %s\n", side, jsonString(filepath.Join(p.Root, side)+"/"), jsonString(p.Extension))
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
	return validCacheFile(filepath.Join(p.Root, "status/demo.collections"))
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
