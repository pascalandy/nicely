// Package client runs SingleFile against a local document.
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
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const Conflict contract.Code = "SINGLEFILE_OUTPUT_CONFLICT"

var (
	ErrUsage    = errors.New("invalid local path")
	ErrResponse = errors.New("incomplete HTML capture")
)

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "SingleFile failed" }

type Client struct {
	Manifest []byte
	browser  string
}

func (c Client) program() wrap.Program {
	return wrap.Program{Name: "single-file", Manifest: c.Manifest, Timeout: 100 * time.Second, OutputLimit: 32 << 20, Env: map[string]string{"NODE_OPTIONS": ""}}
}

func (c *Client) Check(ctx context.Context, call provider.Call) error {
	for _, name := range []string{"node", "chromium", "sleep", "single-file"} {
		p := c.program()
		p.Name = name
		found, problem := wrap.Check(ctx, call, p)
		if problem != nil {
			return &Failure{*problem}
		}
		if name == "chromium" {
			c.browser = found.Path
		}
	}
	return nil
}

func local(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return (ext == ".html" || ext == ".htm") && !strings.Contains(path, ":") && platform.CheckRegularInput(path) == nil
}

// Disable HTML compression so a truncated document cannot pass without its closing tag.
func valid(data []byte) bool {
	b := bytes.TrimSpace(data)
	return utf8.Valid(b) && bytes.Contains(b, []byte("<html")) && bytes.Contains(b, []byte("<head")) && bytes.HasSuffix(b, []byte("</html>"))
}

func (c Client) Capture(ctx context.Context, call provider.Call, dest string) ([]byte, error) {
	input := call.Args[0]
	if !local(input) {
		return nil, ErrUsage
	}
	// SingleFile normalizes its input. Resolve links before it can collapse a following "..".
	path := input
	if !filepath.IsAbs(path) {
		dir, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		path = dir + "/" + path
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	p := c.program()
	p.Input = input
	p.Args = []string{path}
	if dest == "" {
		p.Args = append(p.Args, "--dump-content")
	} else {
		p.Args = append(p.Args, dest)
	}
	p.Args = append(p.Args, c.options()...)
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &Failure{*problem}
	}
	if end.Exit != 0 {
		return nil, &Failure{end.Failed()}
	}
	b := end.Stdout
	if dest != "" {
		b, err = os.ReadFile(dest)
		if err != nil {
			return nil, err
		}
	}
	b = bytes.TrimSpace(b)
	if !valid(b) {
		return nil, ErrResponse
	}
	return b, nil
}

type Result struct {
	Pages     int
	Bytes     int64
	Overwrite bool
}

func (c Client) Save(ctx context.Context, call provider.Call, force bool) (Result, error) {
	input, output := call.Args[0], call.Args[1]
	var pages []page
	if call.Path != "singlefile save" {
		var err error
		pages, err = plan(call)
		if err != nil {
			return Result{}, ErrUsage
		}
	} else if !local(input) {
		return Result{}, ErrUsage
	}
	if output == "-" || platform.CheckDistinctPaths(input, output) != nil {
		return Result{}, ErrUsage
	}
	out := platform.FileOutput{Path: output}
	err := out.Check()
	exists := errors.Is(err, fs.ErrExist)
	if err != nil && !exists {
		return Result{}, ErrUsage
	}
	if exists && !force {
		return Result{Overwrite: true}, fs.ErrExist
	}
	out.Replace = exists
	if call.Flags["dry-run"] == "true" {
		return Result{Overwrite: exists}, nil
	}
	var b []byte
	produce := func(path string) error {
		dir, err := os.MkdirTemp("", "singlefile-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		if len(pages) > 0 {
			b, err = c.archive(ctx, call, dir, pages)
		} else {
			b, err = c.Capture(ctx, call, filepath.Join(dir, "page.html"))
		}
		if err != nil {
			return err
		}
		return os.WriteFile(path, b, 0o600)
	}
	size, err := out.Publish(produce, func(r io.Reader) error {
		actual, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(actual, b) {
			return ErrResponse
		}
		return nil
	})
	if errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	return Result{Bytes: size, Pages: len(pages)}, err
}

func (c Client) options() []string {
	return []string{"--blocked-url-pattern=^(?!file:|data:|blob:|about:)", "--browser-arg=--host-resolver-rules=MAP * ~NOTFOUND", "--browser-executable-path=" + c.browser, "--compress-html=false", "--insert-single-file-comment=false"}
}
