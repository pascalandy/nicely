package client

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func refusal(c provider.Call, code contract.Code, key string) *contract.Outcome {
	o := provider.Fail(c, code, "uv."+key, "uv."+key+"-hint", nil)
	return &o
}

// Diagnostic samples and the observed uv version are in sources/errors.txt and intake.toml.
func upstream(c provider.Call, e wrap.Ended) *contract.Outcome {
	s := string(e.Stderr)
	switch {
	case strings.Contains(s, "Failed to parse"):
		_, o := invalid(c)
		return o
	case strings.Contains(s, "self-dependencies are not permitted"):
		return refusal(c, "UV_REQUIREMENT", "requirement-error")
	case strings.Contains(s, "Package(s) not found for:"):
		return refusal(c, "UV_NOT_FOUND", "not-found")
	}
	o := e.Failed()
	return &o
}

// uv deliberately creates shared lock files. Private output trees must remain private.
func restrictTree(root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fs.ErrInvalid
		}
		if info.Mode().Perm()&0o077 != 0 {
			return os.Chmod(path, info.Mode().Perm()&0o700)
		}
		return nil
	})
}

// Copy distribution metadata only. Never run a target interpreter, startup module or .pth file.
func inspectSite(ctx context.Context, c provider.Call, p wrap.Program, job string) (any, *contract.Outcome) {
	bad := func() (any, *contract.Outcome) {
		o := provider.Fail(c, "UV_INVALID_PATH", "uv.bad", "uv.fix", nil)
		return nil, &o
	}
	if len(c.Args) != 1 {
		return bad()
	}
	site := c.Args[0]
	if entries, err := filepath.Glob(filepath.Join(site, "lib", "python*", "site-packages")); err == nil && len(entries) == 1 {
		site = entries[0]
	}
	root, err := os.OpenRoot(site)
	if err != nil {
		return bad()
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return bad()
	}
	dir, err := os.MkdirTemp("", "uv-inspect-")
	if err != nil {
		return bad()
	}
	defer func() { _ = os.RemoveAll(dir) }()
	args := p.Args
	p.Args = []string{"--offline", "--no-config", "--no-python-downloads", "venv", "--no-project", "--no-cache", dir + "/env"}
	e, o := wrap.Exec(ctx, c, p)
	if o != nil {
		return nil, o
	}
	if e.Exit != 0 {
		return nil, upstream(c, e)
	}
	dirs, _ := filepath.Glob(dir + "/env/lib/python*/site-packages")
	if len(dirs) != 1 {
		o := e.Malformed()
		return nil, &o
	}
	count := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".dist-info") {
			continue
		}
		if !entry.IsDir() {
			return bad()
		}
		target := filepath.Join(dirs[0], entry.Name())
		if os.Mkdir(target, 0o700) != nil {
			return bad()
		}
		for _, key := range []string{"METADATA", "WHEEL"} {
			path := entry.Name() + "/" + key
			st, err := root.Lstat(path)
			if os.IsNotExist(err) && key == "WHEEL" {
				continue
			}
			if err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
				return bad()
			}
			b, err := root.ReadFile(path)
			if err != nil || len(b) == 0 || os.WriteFile(filepath.Join(target, key), b, 0o600) != nil {
				return bad()
			}
		}
		count++
	}
	if job == "sync-check" {
		p.Env["UV_PROJECT_ENVIRONMENT"] = dir + "/env"
		p.Args = append(args, "sync", "--check", "--frozen", "--no-build", "--no-install-project", "--no-index", "--python", "3")
		end, problem := execute(ctx, c, p)
		if problem != nil {
			return nil, problem
		}
		if !strings.Contains(string(end.Stderr), "Would make no changes") || strings.Contains(string(end.Stderr), "Would create") {
			o := end.Malformed()
			return nil, &o
		}
		return true, nil
	}
	p.Args = append(args, "--python", dir+"/env/bin/python")
	e, o = wrap.Exec(ctx, c, p)
	if o != nil {
		return nil, o
	}
	if e.Exit != 0 {
		return nil, upstream(c, e)
	}
	if job == "pip-tree" && count == 0 && len(e.Stdout) == 0 && strings.Contains(string(e.Stderr), "Using Python") {
		return "", nil
	}
	v := decode(job, e.Stdout, string(e.Stderr))
	if v == nil {
		o := e.Malformed()
		return nil, &o
	}
	return v, nil
}
