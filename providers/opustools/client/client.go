package client

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	encoder   = "opusenc"
	decoder   = "opusdec"
	inspector = "opusinfo"
)

// Client holds the manifest that declares the three programs.
type Client struct{ Manifest []byte }

func (c Client) program(name string, args []string) wrap.Program {
	return wrap.Program{Name: name, Args: args, Manifest: c.Manifest, Env: map[string]string{"LC_ALL": "C"}}
}

func (c Client) check(ctx context.Context, call provider.Call, name string) error {
	if _, problem := wrap.Check(ctx, call, c.program(name, nil)); problem != nil {
		return &WrapError{*problem}
	}
	return nil
}

// run starts a program that reads input, and gives its messages. Exit 0 with a message that blames a file is a failure too.
func (c Client) run(ctx context.Context, call provider.Call, name, input string, args []string) ([]string, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(name, args))
	if problem != nil {
		return nil, &WrapError{*problem}
	}
	if err := mapStderr(input, ended.Stderr); err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, errDrift
	}
	return notes(ended.Stderr), nil
}

// local keeps a relative path from acting as an option, or as a URL that opusdec would open.
func local(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return "./" + path
}

func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return usage("input", "%s", err)
	}
	return nil
}
