// Package client runs local Bun operations without executing the project.
package client

import (
	"context"
	"encoding/json"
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

type (
	Client  struct{ Manifest []byte }
	Request struct {
		Operation, Input, Output string
		DryRun                   bool
	}
)

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: "bun", Manifest: c.Manifest, Args: append(args, "--no-env-file", "--config=/dev/null"), Env: map[string]string{"NO_COLOR": "1", "BUN_OPTIONS": "", "BUN_INSTALL_AUTO": "disable"}}
}

func invalid(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, contract.UsageInvalid, "bun.invalid", "bun.fix", nil)
	return &out
}

func (c Client) List(ctx context.Context, call provider.Call) ([]string, *contract.Outcome) {
	if platform.CheckRegularInput("package.json") != nil || (platform.CheckRegularInput("bun.lock") != nil && platform.CheckRegularInput("bun.lockb") != nil) {
		return nil, invalid(call)
	}
	end, problem := wrap.Exec(ctx, call, c.program("pm", "ls"))
	if problem != nil {
		return nil, problem
	}
	if end.Exit != 0 {
		out := end.Failed()
		return nil, &out
	}
	packages, ok := parseList(string(end.Stdout))
	if !ok {
		out := end.Malformed()
		return nil, &out
	}
	installed, err := installedPackages(packages)
	if err != nil {
		out := provider.Fail(call, contract.Runtime, "bun.manifest", "bun.fix", nil)
		return nil, &out
	}
	return installed, nil
}

func (r Request) args(stage string) []string {
	if r.Operation == "pack" {
		return []string{"pm", "pack", "--ignore-scripts", "--quiet", "--filename", stage}
	}
	a := []string{"build", "--no-install", "--no-macros"}
	if r.Operation == "compile" {
		a = append(a, "--compile")
	} else {
		a = append(a, "--footer="+footer)
	}
	return append(a, platform.FileArg(r.Input), "--outfile", stage)
}

// Write never replaces a destination, including one created during the build.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (int64, *contract.Outcome) {
	if r.Operation != "pack" {
		switch filepath.Ext(r.Input) {
		case ".js", ".ts", ".jsx", ".tsx", ".mjs", ".mts", ".cjs", ".cts":
		default:
			return 0, invalid(call)
		}
	}
	if r.Output == "-" || platform.CheckRegularInput(r.Input) != nil || platform.CheckDistinctPaths(r.Input, r.Output) != nil {
		return 0, invalid(call)
	}
	dst := platform.FileOutput{Path: r.Output}
	if err := dst.Check(); err != nil {
		return 0, destination(call, err)
	}
	if r.DryRun {
		_, problem := wrap.Check(ctx, call, c.program())
		return 0, problem
	}
	var problem *contract.Outcome
	produce := func(stage string) error {
		end, p := wrap.Exec(ctx, call, c.program(r.args(stage)...))
		if p != nil {
			problem = p
			return fs.ErrInvalid
		}
		if end.Exit != 0 {
			out := end.Failed()
			problem = &out
			return fs.ErrInvalid
		}
		return nil
	}
	n, err := dst.Publish(produce, func(src io.Reader) error { return verify(r.Operation, src) })
	if problem != nil {
		return 0, problem
	}
	if errors.Is(err, fs.ErrExist) {
		return 0, destination(call, err)
	}
	if err != nil {
		out := provider.Fail(call, contract.Runtime, "bun.failed", "bun.retry", nil)
		return 0, &out
	}
	return n, nil
}

func destination(call provider.Call, err error) *contract.Outcome {
	if errors.Is(err, fs.ErrExist) {
		out := provider.Fail(call, "BUN_OUTPUT_EXISTS", "bun.occupied", "bun.new", nil)
		return &out
	}
	return invalid(call)
}

// Bun lists locked versions even when node_modules is absent or stale.
func installedPackages(locked []string) ([]string, error) {
	items := make([]string, 0, len(locked))
	for _, item := range locked {
		name := item[:strings.LastIndexByte(item, '@')]
		if !fs.ValidPath(name) || name == "." || strings.Contains(name, "/") && (!strings.HasPrefix(name, "@") || strings.Count(name, "/") != 1) {
			return nil, fs.ErrInvalid
		}
		path := filepath.Join("node_modules", name, "package.json")
		if err := platform.CheckRegularInput(path); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		raw, err := os.ReadFile(path)
		var pkg struct{ Version string }
		if err != nil || json.Unmarshal(raw, &pkg) != nil || strings.TrimSpace(pkg.Version) == "" || strings.ContainsAny(pkg.Version, "\r\n\x00") {
			return nil, fs.ErrInvalid
		}
		items = append(items, name+"@"+pkg.Version)
	}
	return items, nil
}

func parseList(s string) ([]string, bool) {
	if s == "" {
		return []string{}, true
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	head, count, ok := strings.Cut(lines[0], " node_modules (")
	if !ok || head == "" || !validCount(count, len(lines)-1) {
		return nil, false
	}
	packages := make([]string, 0, len(lines)-1)
	for i, line := range lines[1:] {
		prefix := "├── "
		if i == len(lines)-2 {
			prefix = "└── "
		}
		item, ok := strings.CutPrefix(line, prefix)
		if !ok || strings.LastIndex(item, "@") < 1 || strings.HasSuffix(item, "@") || strings.ContainsAny(item, "\r\t\x00\x1b") {
			return nil, false
		}
		packages = append(packages, item)
	}
	return packages, true
}
