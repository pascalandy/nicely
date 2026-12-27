// Package client runs zk against an explicitly selected local notebook.
package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Request selects a notebook operation and its optional arguments.
type Request struct {
	Command, Notebook, Title, Match, Section string
	Dry                                      bool
}

type fields = map[string]any

func fail(c provider.Call, code contract.Code, message, hint string) *contract.Outcome {
	o := provider.Fail(c, code, "zk."+message, "zk."+hint, nil)
	return &o
}

func occupied(c provider.Call) *contract.Outcome { return fail(c, "ZK_OCCUPIED", "occupied", "choose") }

func (r *Request) validate(c provider.Call) *contract.Outcome {
	invalid := func() *contract.Outcome { return fail(c, "ZK_INVALID_NOTEBOOK", "invalid", "fix") }
	if r.Notebook == "" || r.Notebook == "-" {
		return invalid()
	}
	// Resolve links before zk cleans ".." components in its arguments.
	path := strings.TrimRight(r.Notebook, "/")
	if path == "" {
		path = "/"
	}
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return invalid()
		}
		path = cwd + "/" + path
	}
	if r.Command == "init" {
		if _, err := os.Lstat(path); err == nil {
			return occupied(c)
		} else if !errors.Is(err, os.ErrNotExist) {
			return invalid()
		}
		parent, name := filepath.Split(path)
		base, err := filepath.EvalSymlinks(parent)
		if err != nil || name == "." || name == ".." {
			return invalid()
		}
		r.Notebook = filepath.Join(base, name)
		return nil
	}
	base, err := filepath.EvalSymlinks(path)
	if err != nil {
		return invalid()
	}
	r.Notebook = base
	if r.Command == "new" || r.Command == "preview" {
		if _, err := os.ReadDir(base + "/.zk/templates"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return invalid()
		}
	}
	if platform.CheckRegularInput(r.Notebook+"/.zk/config.toml") != nil {
		return invalid()
	}
	if (r.Command == "new" || r.Command == "preview") && strings.TrimSpace(r.Title) == "" ||
		r.Command == "config" && r.Section != "aliases" && r.Section != "filters" && r.Section != "extras" {
		return fail(c, contract.UsageInvalid, "usage", "options")
	}
	return nil
}

// Run checks prerequisites before either planning or invoking zk.
func (r Request) Run(ctx context.Context, c provider.Call, manifest []byte) (fields, *contract.Outcome) {
	p := wrap.Program{Name: "zk", Manifest: manifest, Env: map[string]string{"ZK_NOTEBOOK_DIR": "", "LC_ALL": "C"}}
	if _, bad := wrap.Check(ctx, c, p); bad != nil {
		return nil, bad
	}
	if bad := r.validate(c); bad != nil || r.Dry {
		return nil, bad
	}
	if r.Command == "new" || r.Command == "preview" {
		return r.note(ctx, c, p)
	}
	dir := platform.FileArg(r.Notebook)
	p.Args = []string{"--notebook-dir", dir, "--no-input"}
	switch r.Command {
	case "init":
		p.Args = append(p.Args, "init", dir)
	case "index":
		p.Args = append(p.Args, "index")
	case "config":
		p.Args = append(p.Args, "config", "--list", r.Section, "--format", "json", "--quiet", "--no-pager")
	case "tags":
		p.Args = append(p.Args, "tag", "list", "--no-pager", "--quiet", "--format", "json")
	case "list", "graph":
		p.Args = append(p.Args, r.Command, "--quiet", "--format", "json")
		if r.Command == "list" {
			p.Args = append(p.Args, "--no-pager")
		}
		if r.Match != "" {
			p.Args = append(p.Args, "--match="+r.Match)
		}
	}
	e, bad := wrap.Exec(ctx, c, p)
	if bad != nil {
		return nil, bad
	}
	if e.Exit != 0 {
		o := e.Failed()
		return nil, &o
	}
	if result := r.decode(e.Stdout); result != nil {
		return result, nil
	}
	o := e.Malformed()
	return nil, &o
}
