// Package client runs qrencode through sdk/wrap, and compares each result with a second drawing of its data.
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares qrencode.
type Client struct{ Manifest []byte }

// Request describes the image files of one call.
type Request struct {
	Options
	Output        string
	DryRun, Force bool
	// Confirmed lists the outputs that the user agreed to replace.
	Confirmed []string
}

// File is one published image. Bytes stays 0 in a dry run.
type File struct {
	Path  string
	Bytes int64
}

// Result describes the published images, or the plan of a dry run.
type Result struct {
	Files                    []File
	Format, Level            string
	Version, Modules, Pixels int
	Margin, DataBytes        int
	// DPI is 0 for a format that holds no resolution.
	DPI               int
	Contrast          float64
	Creates, Replaces bool
}

func (c Client) program(args []string) wrap.Program {
	return wrap.Program{Name: "qrencode", Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: c.Manifest}
}

func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program(nil)); problem != nil {
		return &WrapError{*problem}
	}
	return nil
}

func (c Client) run(ctx context.Context, call provider.Call, args []string) ([]byte, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(args))
	if problem != nil {
		return nil, &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return nil, mapStderr(ended.Stderr)
	}
	return ended.Stdout, nil
}

func (c Client) matrix(ctx context.Context, call provider.Call, s symbol) (matrix, int, error) {
	raw, err := c.run(ctx, call, s.args("ASCII", 0, "-"))
	if err != nil {
		return nil, 0, err
	}
	m, err := parseMatrix(raw)
	if err != nil {
		return nil, 0, err
	}
	version, err := m.version(s.Micro)
	return m, version, err
}

func (r Request) output(path string) platform.FileOutput {
	return platform.FileOutput{Path: path, Replace: r.Force || slices.Contains(r.Confirmed, path)}
}

// plan checks each destination and completes the result that both modes share.
func (r Request) plan(s symbol, m matrix, version int, paths []string) (Result, error) {
	res := Result{
		Format: s.Format, Level: s.Level, Version: version, Modules: len(m), Pixels: (len(m) + 2*s.margin) * s.size,
		Margin: s.margin, DataBytes: s.dataBytes, Contrast: contrast(s.fore, s.back),
	}
	if s.Format != "eps" && s.Format != "xpm" {
		res.DPI = s.dpi
	}
	if res.Pixels > maxEdge {
		return res, invalid("pixels", "the image would be %d pixels wide, and the limit is %d", res.Pixels, maxEdge)
	}
	occupied, err := r.checkOutputs(paths)
	if err != nil {
		return res, err
	}
	res.Creates, res.Replaces = occupied < len(paths), occupied > 0
	for _, path := range paths {
		res.Files = append(res.Files, File{Path: path})
	}
	return res, nil
}

// checkOutputs counts the outputs to replace, and lists together all those that need consent.
func (r Request) checkOutputs(paths []string) (int, error) {
	var refused []string
	occupied := 0
	for _, path := range paths {
		if r.Input != "" {
			if err := platform.CheckDistinctPaths(r.Input, path); err != nil {
				return 0, invalid("output", "%s", err)
			}
		}
		var exists *OverwriteRequiredError
		if err := mapOutput(path, r.output(path).Check()); errors.As(err, &exists) {
			refused = append(refused, path)
		} else if err != nil {
			return 0, invalid("output", "%s", err)
		}
		if _, err := os.Lstat(path); err == nil {
			occupied++
		}
	}
	if refused != nil {
		return 0, &OverwriteRequiredError{refused}
	}
	return occupied, nil
}

// Encode writes one symbol to one image file.
func (c Client) Encode(ctx context.Context, call provider.Call, r Request) (Result, error) {
	s, err := r.prepareImage(r.Output)
	if err != nil {
		return Result{}, err
	}
	if _, err := r.checkOutputs([]string{r.Output}); err != nil {
		return Result{}, err
	}
	if err := c.check(ctx, call); err != nil {
		return Result{}, err
	}
	m, version, err := c.matrix(ctx, call, s)
	if err != nil {
		return Result{}, err
	}
	res, err := r.plan(s, m, version, []string{r.Output})
	if err != nil || r.DryRun {
		return res, err
	}
	res.Files[0].Bytes, err = r.output(r.Output).Publish(func(stage string) error {
		if _, err := c.run(ctx, call, s.imageArgs(platform.FileArg(stage))); err != nil || s.Format != "xpm" {
			return err
		}
		raw, err := os.ReadFile(stage)
		if err != nil {
			return err
		}
		return os.WriteFile(stage, repairXPM(raw), 0o600)
	}, s.verify(m))
	return res, mapOutput(r.Output, err)
}

func (s symbol) verify(m matrix) func(io.Reader) error {
	return func(r io.Reader) error {
		raw, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		return s.checkImage(raw, m)
	}
}

// Split writes the data over structured symbols, each in its own numbered image.
// qrencode writes them only as files, so both modes make them in a private temporary folder.
func (c Client) Split(ctx context.Context, call provider.Call, r Request) (Result, error) {
	s, err := r.prepareImage(r.Output)
	if err != nil {
		return Result{}, err
	}
	if s.version == 0 {
		return Result{}, invalid("split", "structured symbols need --symbol-version")
	}
	if _, name := filepath.Split(r.Output); strings.TrimSuffix(name, filepath.Ext(name)) == "" {
		return Result{}, invalid("output", "the output has no file name")
	}
	if err := c.check(ctx, call); err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp("", "ncly-qrencode-")
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	drawings, err := c.structured(ctx, call, s.args("ASCII", 0, filepath.Join(dir, "drawing.txt"), "-S"), dir, "drawing-*.txt")
	if err != nil {
		return Result{}, err
	}
	ext := filepath.Ext(r.Output)
	paths, matrices, version := make([]string, len(drawings)), make([]matrix, len(drawings)), 0
	for i, raw := range drawings {
		paths[i] = fmt.Sprintf("%s-%02d%s", strings.TrimSuffix(r.Output, ext), i+1, ext)
		if matrices[i], err = parseMatrix(raw); err != nil {
			return Result{}, err
		}
		if version, err = matrices[i].version(false); err != nil || version != s.version {
			return Result{}, errors.Join(errors.New("a symbol has another version"), err)
		}
	}
	res, err := r.plan(s, matrices[0], version, paths)
	if err != nil || r.DryRun {
		return res, err
	}
	images, err := c.structured(ctx, call, s.imageArgs(filepath.Join(dir, "image"), "-S"), dir, "image-*")
	if err != nil {
		return Result{}, err
	}
	if len(images) != len(matrices) {
		return Result{}, errors.New("the number of images differs from the number of symbols")
	}
	for i, raw := range images {
		if s.Format == "xpm" {
			raw = repairXPM(raw)
			images[i] = raw
		}
		if err := s.checkImage(raw, matrices[i]); err != nil {
			return Result{}, err
		}
	}
	for i, raw := range images {
		res.Files[i].Bytes, err = r.output(paths[i]).Publish(func(stage string) error {
			return os.WriteFile(stage, raw, 0o600)
		}, s.verify(matrices[i]))
		if err != nil {
			err = mapOutput(paths[i], err)
			if i > 0 {
				err = &PartialError{Path: paths[i], Done: i, Total: len(paths), Cause: err}
			}
			return Result{}, err
		}
	}
	return res, nil
}

// structured runs qrencode -S and reads its numbered files in order.
func (c Client) structured(ctx context.Context, call provider.Call, args []string, dir, pattern string) ([][]byte, error) {
	if _, err := c.run(ctx, call, args); err != nil {
		return nil, err
	}
	names, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return nil, err
	}
	if len(names) < 1 || len(names) > 16 {
		return nil, fmt.Errorf("%d structured symbols, not 1 to 16", len(names))
	}
	files := make([][]byte, len(names))
	for i, name := range names {
		if files[i], err = os.ReadFile(name); err != nil {
			return nil, err
		}
	}
	return files, nil
}
