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
	if job == "new" {
		if _, err := time.Parse(time.DateOnly, a[1]); err != nil {
			return Result{Code: Invalid}
		}
		data, ok := readJournal(a[0])
		if !ok {
			return Result{Code: Invalid}
		}
		return prepare(ctx, call, p, job, nil, data)
	}
	var initial []byte
	src := a[0]
	if job == "import" {
		src = a[1]
		var ok bool
		initial, ok = readJournal(a[0])
		if !ok {
			return Result{Code: Invalid}
		}
	}
	data, ok := readJournal(src)
	if !ok {
		return Result{Code: Invalid}
	}
	out := platform.FileOutput{Path: a[len(a)-1], Replace: force}
	for _, in := range a[:len(a)-1] {
		if platform.CheckDistinctPaths(in, out.Path) != nil {
			return Result{Code: Invalid}
		}
	}
	if err := out.Check(); err != nil {
		return outputError(err)
	}
	if call.Flags["dry-run"] == "true" {
		r := prepare(ctx, call, p, job, initial, data)
		_, err := os.Lstat(out.Path)
		r.Overwrite = err == nil
		return r
	}
	var r Result
	size, err := out.Publish(func(stage string) error {
		r = prepare(ctx, call, p, job, initial, data)
		if r.Failure != nil || r.Code != "" {
			return fs.ErrInvalid
		}
		return os.WriteFile(stage, r.content, 0o600)
	}, func(in io.Reader) error {
		got, err := io.ReadAll(in)
		if err != nil || !bytes.Equal(got, r.content) {
			return errors.New("staged journal differs from verified result")
		}
		return nil
	})
	if r.Failure != nil || r.Code != "" {
		return r
	}
	if err != nil {
		return outputError(err)
	}
	return Result{Size: size}
}

func outputError(err error) Result {
	switch {
	case errors.Is(err, fs.ErrExist):
		return Result{Code: contract.ConfirmationRequired}
	case errors.Is(err, platform.ErrOutputChanged):
		return Result{Code: Conflict}
	case errors.Is(err, fs.ErrInvalid), errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrPermission):
		return Result{Code: Invalid}
	default:
		return Result{Code: contract.Runtime}
	}
}

func prepare(ctx context.Context, call provider.Call, p wrap.Program, job string, initial, content []byte) Result {
	a := call.Args
	// Keep hledger's implicit .latest writes next to disposable copies.
	dir, err := os.MkdirTemp("", "hledger-")
	if err != nil {
		return Result{Code: contract.Runtime}
	}
	defer func() { _ = os.RemoveAll(dir) }()
	main := filepath.Join(dir, "main.journal")
	data := filepath.Join(dir, "data.journal")
	marker := filepath.Join(dir, ".latest.data.journal")
	if os.WriteFile(data, content, 0o600) != nil || os.WriteFile(main, initial, 0o600) != nil {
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
	return verifyBatch(ctx, call, p, job, main, marker, initial)
}

func verifyBatch(ctx context.Context, call provider.Call, p wrap.Program, job, main, marker string, initial []byte) Result {
	path := main
	if job == "catchup" {
		path = marker
	}
	content, err := os.ReadFile(path)
	if err != nil || len(content) == 0 || content[len(content)-1] != '\n' {
		return Result{Code: contract.Runtime}
	}
	if job == "catchup" {
		for _, line := range bytes.Split(bytes.TrimSuffix(content, []byte("\n")), []byte("\n")) {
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
	return Result{content: content}
}
