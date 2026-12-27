package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Even a preview opens notebook.db. Stage only the configuration and templates.
func stage(dir, src string) error {
	if err := os.Mkdir(dir+"/.zk", 0o700); err != nil {
		return err
	}
	config, err := os.ReadFile(src + "/.zk/config.toml")
	if err != nil {
		return err
	}
	if err = os.WriteFile(dir+"/.zk/config.toml", config, 0o600); err != nil {
		return err
	}
	templates := src + "/.zk/templates"
	if _, err = os.Stat(templates); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return os.CopyFS(dir+"/.zk/templates", os.DirFS(templates))
}

func (r Request) note(ctx context.Context, c provider.Call, p wrap.Program) (fields, *contract.Outcome) {
	dir, err := os.MkdirTemp("", "zk-")
	if err != nil {
		return nil, fail(c, contract.Runtime, "stage", "space")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil || stage(dir, r.Notebook) != nil {
		return nil, fail(c, "ZK_INVALID_NOTEBOOK", "invalid", "fix")
	}
	mode := "--print-path"
	if r.Command == "preview" {
		mode = "--dry-run"
	}
	p.Args = []string{"--notebook-dir", dir, "--no-input", "new", mode, "--title=" + r.Title, dir}
	e, bad := wrap.Exec(ctx, c, p)
	if bad != nil {
		return nil, bad
	}
	if e.Exit != 0 {
		o := e.Failed()
		return nil, &o
	}
	raw := e.Stdout
	if r.Command == "preview" {
		raw = e.Stderr
	}
	path := strings.TrimSuffix(string(raw), "\n")
	name := filepath.Base(path)
	if !filepath.IsLocal(name) || name == "." || path != filepath.Join(dir, name) {
		o := e.Malformed()
		return nil, &o
	}
	dest := r.Notebook + "/" + name
	if r.Command == "preview" {
		return fields{"path": dest, "content": string(e.Stdout), "bytes": len(e.Stdout)}, nil
	}
	if platform.CheckRegularInput(path) != nil {
		o := e.Malformed()
		return nil, &o
	}
	return publish(c, path, dest)
}

func publish(c provider.Call, path, dest string) (fields, *contract.Outcome) {
	output := platform.FileOutput{Path: dest}
	if err := output.Check(); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, occupied(c)
		}
		return nil, fail(c, contract.Runtime, "stage", "space")
	}
	content, err := os.ReadFile(path)
	if err != nil || len(content) == 0 {
		return nil, fail(c, contract.Runtime, "empty", "template")
	}
	size, err := output.Publish(func(stage string) error { return os.WriteFile(stage, content, 0o600) }, func(reader io.Reader) error {
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		if !bytes.Equal(content, data) {
			return os.ErrInvalid
		}
		return nil
	})
	if errors.Is(err, os.ErrExist) {
		return nil, occupied(c)
	}
	if err != nil {
		return nil, fail(c, contract.Runtime, "stage", "space")
	}
	return fields{"path": dest, "bytes_written": size}, nil
}
