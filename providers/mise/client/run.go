package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func copyInput(src, dst string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, mode)
}

func (p Plan) invoke(ctx context.Context, c provider.Call, args ...string) (wrap.Ended, *contract.Outcome) {
	prog := p.program
	prog.Args = append([]string{"--cd", p.project}, args...)
	e, issue := wrap.Exec(ctx, c, prog)
	if issue == nil && e.Exit != 0 {
		// tasks validate reports diagnostic counts on exit 1 (sources/help.txt:17603).
		if c.Path == "mise tasks validate" && e.Exit == 1 {
			return e, nil
		}
		// sources/help.txt, fmt --check. The fixture diagnostic is in intake.toml.
		if c.Path == "mise check" && e.Exit == 1 && bytes.Contains(e.Stderr, []byte("Following config files are not properly formatted:")) {
			return e, nil
		}
		return e, failed(c)
	}
	return e, issue
}

func (p Plan) arguments(ctx context.Context, c provider.Call) ([]string, *contract.Outcome) {
	a := c.Args
	switch c.Path {
	case "mise version":
		return []string{"version", "--json"}, nil
	case "mise manual":
		return []string{"--help"}, nil
	case "mise registry":
		return []string{"registry", "--json"}, nil
	case "mise backends":
		return []string{"backends", "ls"}, nil
	case "mise install-into":
		for _, f := range []string{"install", "list-all"} {
			if copyInput(pluginScript(a[2], f), filepath.Join(p.program.Env["MISE_DATA_DIR"], "plugins", a[0], "bin", f), 0o700) != nil {
				return nil, bad(c)
			}
		}
		return []string{"install-into", a[0] + "@" + a[1], filepath.Join(p.root, "export")}, nil
	case "mise list", "mise where", "mise exec":
		// A local-only version list lets mise resolve a name absent from its registry.
		bin := filepath.Join(p.program.Env["MISE_DATA_DIR"], "plugins", a[0], "bin")
		if os.MkdirAll(bin, 0o700) != nil || os.WriteFile(filepath.Join(bin, "list-all"), []byte("#!/bin/sh\necho local\n"), 0o700) != nil {
			return nil, failed(c)
		}
		local := filepath.Join(p.root, "local")
		if copyInput(a[1], filepath.Join(local, "bin", a[0]), 0o700) != nil {
			return nil, bad(c)
		}
		tool := a[0] + "@local"
		if _, issue := p.invoke(ctx, c, "link", tool, local); issue != nil {
			return nil, issue
		}
		if c.Path == "mise list" {
			return []string{"ls", "--json"}, nil
		}
		if c.Path == "mise where" {
			return []string{"where", tool}, nil
		}
		return []string{"exec", tool, "--", a[0]}, nil
	}
	p.program.Env["MISE_TRUSTED_CONFIG_PATHS"] = p.project
	if copyInput(a[0], filepath.Join(p.project, "mise.toml"), 0o600) != nil {
		return nil, bad(c)
	}
	switch c.Path {
	case "mise format":
		return []string{"fmt"}, nil
	case "mise check":
		return []string{"fmt", "--check"}, nil
	case "mise tasks list":
		return []string{"tasks", "ls", "--json"}, nil
	case "mise tasks info":
		return []string{"tasks", "info", a[1], "--json"}, nil
	case "mise tasks docs":
		return []string{"generate", "task-docs"}, nil
	case "mise tasks validate":
		return []string{"tasks", "validate", "--json"}, nil
	case "mise run":
		return []string{"run", a[1]}, nil
	default:
		return []string{"tasks", strings.TrimPrefix(c.Path, "mise tasks "), a[1]}, nil
	}
}

// Run invokes mise only after consent and checks the result before publication.
func (p Plan) Run(ctx context.Context, c provider.Call) (string, int, *contract.Outcome) {
	args, issue := p.arguments(ctx, c)
	if issue != nil {
		return "", 0, issue
	}
	e, issue := p.invoke(ctx, c, args...)
	if issue != nil {
		return "", 0, issue
	}
	if c.Path == "mise install-into" {
		if err := p.install(); err != nil {
			return "", 0, publishFailure(c, err)
		}
		return p.Output, 1, nil
	}
	text, count, ok := p.decode(c, e)
	if !ok {
		return "", 0, failed(c)
	}
	if p.Output != "" {
		content := []byte(text)
		_, err := (platform.FileOutput{Path: p.Output}).Publish(func(path string) error { return os.WriteFile(path, content, 0o600) }, func(r io.Reader) error {
			b, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(b, content) {
				return fs.ErrInvalid
			}
			return nil
		})
		if err != nil {
			return "", 0, publishFailure(c, err)
		}
	}
	return text, count, nil
}

func publishFailure(c provider.Call, err error) *contract.Outcome {
	if errors.Is(err, fs.ErrExist) {
		return occupied(c)
	}
	return failed(c)
}

func (p Plan) install() error {
	src := filepath.Join(p.root, "export")
	parent, _ := filepath.Split(p.Output)
	if parent == "" {
		parent = "."
	}
	stage, err := os.MkdirTemp(parent, ".ncly-mise-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	// Keep the caller's directory semantics even when a symlink precedes "..".
	dst, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer func() { _ = dst.Close() }()
	found := false
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return fs.ErrInvalid
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return fs.ErrInvalid
		}
		mode := fs.FileMode(0o600)
		if info.Mode()&0o111 != 0 {
			if info.Size() == 0 {
				return fs.ErrInvalid
			}
			mode = 0o700
			found = true
		}
		if err := dst.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return dst.WriteFile(rel, data, mode)
	})
	if err != nil || !found {
		return fs.ErrInvalid
	}
	return publishDirectory(stage, p.Output)
}
