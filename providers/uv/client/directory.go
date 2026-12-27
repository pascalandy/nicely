package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Directory creates an isolated wheel target, never merging into an existing tree.
func Directory(ctx context.Context, c provider.Call, m []byte) *contract.Outcome {
	p := wrap.Program{Name: "uv", Manifest: m, Timeout: 30 * time.Second, Env: environment()}
	if _, failure := wrap.Check(ctx, c, p); failure != nil {
		return failure
	}
	bad := func() *contract.Outcome { o := provider.Fail(c, "UV_INVALID_PATH", "uv.bad", "uv.fix", nil); return &o }
	failed := func(err error) *contract.Outcome {
		code := contract.Runtime
		if errors.Is(err, fs.ErrExist) {
			code = "UV_OUTPUT_CONFLICT"
		}
		o := provider.Fail(c, code, "uv.failed", "uv.retry", nil)
		return &o
	}
	if len(c.Args) != 2 {
		return bad()
	}
	out := c.Args[len(c.Args)-1]
	parent, leaf := filepath.Split(out)
	if parent == "" {
		parent = "./"
	}
	if leaf == "" || leaf == "." || leaf == ".." || out == "-" {
		return bad()
	}
	if _, err := os.Lstat(out); err == nil {
		return refusal(c, "UV_OCCUPIED", "occupied")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return bad()
	}
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return bad()
	}
	w, ok := loadWheel(c.Args[0])
	if !ok {
		return bad()
	}
	if c.Flags["dry-run"] == "true" {
		return nil
	}
	dir, err := os.MkdirTemp(parent, ".ncly-uv-")
	if err != nil {
		return failed(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	dest := filepath.Join(dir, "target")
	p.Args = []string{"--offline", "--no-config", "--no-cache", "--no-python-downloads", "--directory", dir}
	if err := w.stage(dir); err != nil {
		return failed(err)
	}
	if c.Path == "uv pip install" {
		p.Args = append(p.Args, "pip", "install", w.requirement)
	} else {
		p.Args = append(p.Args, "pip", "sync", "requirements.in")
	}
	p.Args = append(p.Args, "--no-build", "--no-index", "--find-links", ".", "--python", "3", "--target", "target", "--link-mode", "copy")
	e, failure := wrap.Exec(ctx, c, p)
	if failure != nil {
		return failure
	}
	if e.Exit != 0 {
		return upstream(c, e)
	}
	if !w.verified(dest) {
		return failed(fs.ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return failed(err)
	}
	if err := restrictTree(dest); err != nil {
		return failed(err)
	}
	if err := publishDirectory(dest, out); err != nil {
		return failed(err)
	}
	return nil
}
