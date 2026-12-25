package client

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// source is the input that preparation read and jpegoptim accepted.
type source struct {
	raw   []byte
	photo photo
	// path has no symlink, because jpegoptim skips one with exit 0.
	path string
}

// load reads an input of at most limit bytes.
func load(input string, limit int64) (source, error) {
	path, err := filepath.EvalSymlinks(input)
	if err != nil {
		return source{}, &InvalidError{Part: "input", Path: input, Cause: err}
	}
	f, err := os.Open(path)
	if err != nil {
		return source{}, &InvalidError{Part: "input", Path: input, Cause: err}
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err == nil && info.Size() > limit {
		return source{}, &TooLargeError{input}
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return source{}, err
	}
	if int64(len(raw)) > limit {
		return source{}, &TooLargeError{input}
	}
	p, err := parse(raw)
	if p.width*p.height > MaxPixels {
		return source{}, &TooLargeError{input}
	}
	if err != nil {
		return source{}, &InputError{input}
	}
	return source{raw: raw, photo: p, path: path}, nil
}

// probe asks jpegoptim to decode the first image without writing a result.
// Data after that image counts as damage for --nofix, so a copy leaves it out.
func (c Client) probe(ctx context.Context, call provider.Call, r Request, s source) (report, error) {
	path := s.path
	if len(s.photo.trailing) > 0 {
		dir, err := os.MkdirTemp("", "ncly-jpegoptim-")
		if err != nil {
			return report{}, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path = filepath.Join(dir, "primary.jpg")
		if err := os.WriteFile(path, s.raw[:s.photo.primary], 0o600); err != nil {
			return report{}, err
		}
	}
	// A lossy decode can count the end marker of a valid image as damage.
	// So the lossless decode of the same data finds damage for every mode.
	lossless := r
	lossless.Quality, lossless.Size, lossless.Retry = "", "", false
	got, err := c.report(ctx, call, r.Input, path, append([]string{"--nofix"}, lossless.options()...))
	if err == nil && r.Mode == Compress {
		got, err = c.report(ctx, call, r.Input, path, r.options())
	}
	if err == nil && got.before != int64(s.photo.primary) {
		return report{}, errReport
	}
	return got, err
}

// report runs jpegoptim without a result file and reads its report of path.
func (c Client) report(ctx context.Context, call provider.Call, input, path string, options []string) (report, error) {
	args := append([]string{"--csv", "--noaction"}, options...)
	ended, problem := wrap.Exec(ctx, call, c.program(input, append(args, platform.FileArg(path))))
	if problem != nil {
		return report{}, &WrapError{*problem}
	}
	got, rejected, err := readReport(ended.Stdout)
	switch {
	case ended.Exit == 1 && rejected:
		return report{}, &InputError{input}
	case ended.Exit != 0 || rejected:
		return report{}, &WrapError{ended.Failed()}
	case err != nil:
		return report{}, &WrapError{ended.Malformed()}
	}
	return got, nil
}
