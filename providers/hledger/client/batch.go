package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func batch(ctx context.Context, call provider.Call, p wrap.Program, job string, force bool) Result {
	a := call.Args
	var out platform.FileOutput
	if job != "new" {
		out = platform.FileOutput{Path: a[len(a)-1], Replace: force}
		for _, src := range a[:len(a)-1] {
			if platform.CheckDistinctPaths(src, out.Path) != nil {
				return Result{Code: Invalid}
			}
		}
		if err := out.Check(); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return Result{Overwrite: true, Code: contract.ConfirmationRequired}
			}
			return Result{Code: Invalid}
		}
		if call.Flags["dry-run"] == "true" {
			_, err := os.Stat(out.Path)
			return Result{Overwrite: err == nil}
		}
	} else if _, err := time.Parse(time.DateOnly, a[1]); err != nil {
		return Result{Code: Invalid}
	}

	// Keep hledger's implicit .latest writes next to disposable copies.
	dir, err := os.MkdirTemp("", "hledger-")
	if err != nil {
		return Result{Code: contract.Runtime}
	}
	defer func() { _ = os.RemoveAll(dir) }()
	main := filepath.Join(dir, "main.journal")
	data := filepath.Join(dir, "data.journal")
	marker := filepath.Join(dir, ".latest.data.journal")
	src := a[0]
	var initial []byte
	if job == "import" {
		src = a[1]
		initial, err = os.ReadFile(a[0])
		if err != nil {
			return Result{Code: Invalid}
		}
	}
	b, err := os.ReadFile(src)
	if err != nil || os.WriteFile(data, b, 0o600) != nil || os.WriteFile(main, initial, 0o600) != nil {
		return Result{Code: contract.Runtime}
	}
	if job == "new" {
		if os.WriteFile(marker, []byte(a[1]+"\n"), 0o600) != nil {
			return Result{Code: contract.Runtime}
		}
		p.Args = append(base("print", data), "--new")
		return execute(ctx, call, p)
	}
	p.Args = append(base("import", main), data)
	if job == "catchup" {
		p.Args = append(p.Args, "--catchup")
	}
	if r := execute(ctx, call, p); r.Failure != nil || r.Code != "" {
		return r
	}
	return publish(ctx, call, p, out, job, main, marker, initial)
}

func publish(ctx context.Context, call provider.Call, p wrap.Program, out platform.FileOutput, job, main, marker string, initial []byte) Result {
	path := main
	if job == "catchup" {
		path = marker
	}
	content, err := os.ReadFile(path)
	if err != nil || len(content) == 0 {
		return Result{Code: contract.Runtime}
	}
	if job == "catchup" {
		for _, line := range bytes.Split(bytes.TrimSpace(content), []byte("\n")) {
			if _, err := time.Parse(time.DateOnly, string(line)); err != nil {
				return Result{Code: contract.Runtime}
			}
		}
	} else {
		if !bytes.HasPrefix(content, initial) || len(content) == len(initial) {
			return Result{Code: contract.Runtime}
		}
		p.Args = base("check", main)
		if r := execute(ctx, call, p); r.Failure != nil || r.Code != "" {
			return r
		}
	}
	size, err := out.Publish(func(stage string) error { return os.WriteFile(stage, content, 0o600) }, func(in io.Reader) error {
		got, err := io.ReadAll(in)
		if err != nil || !bytes.Equal(got, content) {
			return fs.ErrInvalid
		}
		return nil
	})
	if err != nil {
		return Result{Code: contract.Runtime}
	}
	return Result{Size: size}
}
