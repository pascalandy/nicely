package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// CompressRequest describes one new archive or compressed file.
type CompressRequest struct {
	Output, Format        string
	Inputs                []string
	Level                 *int
	Fast, Slow            bool
	FollowSymlinks        bool
	SkipHidden, Gitignore bool
	Force, DryRun         bool
}

// CompressResult describes the published file, or the plan of a dry run.
type CompressResult struct {
	Format    string
	Written   int64
	Skipped   int
	Overwrite bool
	Totals
}

func parentOf(path string) string {
	if at := strings.LastIndexByte(path, '/'); at >= 0 {
		return path[:at+1]
	}
	return "."
}

func (r CompressRequest) outputFormat() (format, error) {
	_, f := splitName(r.Output[strings.LastIndexByte(r.Output, '/')+1:])
	if r.Format != "" {
		var err error
		if f, err = parseFormat(r.Format); err != nil {
			return f, err
		}
	}
	switch {
	case f.empty():
		return f, fail(CodeUnknownFormat, "unknown_format", r.Output)
	case f.archive == "rar":
		return f, invalid("rar", "ouch writes no rar file")
	}
	return f, nil
}

// place checks the output and picks the folder of the private work, outside each input.
func (r CompressRequest) place(s *sources) (out platform.FileOutput, was state, work string, err error) {
	was = stateOf(r.Output)
	out = platform.FileOutput{Path: r.Output, Replace: r.Force}
	for _, input := range r.Inputs {
		if err := platform.CheckDistinctPaths(input, r.Output); err != nil {
			return out, was, "", invalid("output", "%s", err)
		}
	}
	if err := out.Check(); err != nil {
		return out, was, "", mapOutput(r.Output, err)
	}
	// A file that another program makes later is not the one that --force allows.
	out.Replace = was.info != nil
	work = parentOf(r.Output)
	inside, err := s.holds(work)
	if err != nil || !inside {
		return out, was, work, err
	}
	if out.Replace {
		return out, was, "", invalid("inside", "the existing output lies in an input folder")
	}
	work = os.TempDir()
	if inside, err = s.holds(work); err == nil && inside {
		err = invalid("inside", "the output and the temporary folder lie in an input folder")
	}
	return out, was, work, err
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return fail(CodeOutputConflict, "output_conflict", path)
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{path}
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, "permission_denied", path)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrInvalid):
		return invalid("output", "%s", err)
	}
	return err
}

// Compress writes the inputs to a private file, extracts it again to compare each byte, then publishes it.
func (c Client) Compress(ctx context.Context, call provider.Call, r CompressRequest) (CompressResult, error) {
	var res CompressResult
	checkOutput := platform.WatchOutput(r.Output)
	if err := c.Check(ctx, call); err != nil {
		return res, err
	}
	f, err := r.outputFormat()
	if err != nil {
		return res, err
	}
	level, err := f.levelArgs(r.Level, r.Fast, r.Slow)
	if err != nil {
		return res, err
	}
	s, err := r.readInputs(f)
	if err != nil {
		return res, err
	}
	res.Format = f.String()
	out, was, parent, err := r.place(s)
	if res.Overwrite = out.Replace; err != nil {
		return res, err
	}
	if r.Force && !r.DryRun && checkOutput() != nil {
		return res, fail(CodeOutputConflict, "output_conflict", r.Output)
	}
	if r.DryRun {
		var t tree
		for _, m := range s.members {
			t.add(m)
		}
		res.Totals, res.Skipped = t.Totals, s.skipped
		return res, nil
	}
	work, err := workFolder(parent)
	if err != nil {
		return res, err
	}
	defer removeTree(work)
	stage := work + "/result." + f.String()
	args := append([]string{"--quiet", "--yes", "compress", "--format", f.String()}, level...)
	for flag, on := range map[string]bool{"--follow-symlinks": r.FollowSymlinks, "--hidden": r.SkipHidden, "--gitignore": r.Gitignore} {
		if on {
			args = append(args, flag)
		}
	}
	args = append(args, "--")
	for _, input := range r.Inputs {
		args = append(args, platform.FileArg(input))
	}
	if _, err := c.run(ctx, call, r.Inputs[0], Reading{}, append(args, platform.FileArg(stage))...); err != nil {
		return res, packing(r.Output, err)
	}
	if err := c.compare(ctx, call, s, stage, work, &res); err != nil {
		return res, err
	}
	sum, err := digest(stage)
	if err != nil {
		return res, err
	}
	res.Written, err = out.Publish(
		func(private string) error { return move(stage, private) },
		func(content io.Reader) error {
			h := sha256.New()
			if _, err := io.Copy(h, content); err != nil {
				return err
			}
			if !bytes.Equal(h.Sum(nil), sum) {
				return errShape(r.Output, "the checked file changed")
			}
			// This is the last step before the replacement, so another program has the least time to write between them.
			if out.Replace && !was.same(r.Output) {
				return platform.ErrOutputChanged
			}
			return nil
		},
	)
	if r.Force && errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	if err != nil {
		return res, mapOutput(r.Output, err)
	}
	return res, nil
}

// packing keeps only the refusals of an input. The caller gave no archive, so a bad one is a failure of the run.
func packing(output string, err error) error {
	refusal, ok := errors.AsType[*CodeError](err)
	if !ok || refusal.Code == CodePermissionDenied || refusal.Code == CodeUnsupportedInput {
		return err
	}
	return errShape(output, "%s", refusal)
}

// compare extracts the new file and checks each member against its source.
func (c Client) compare(ctx context.Context, call provider.Call, s *sources, stage, work string, res *CompressResult) error {
	single := ""
	if s.f.archive == "" {
		for name := range s.members {
			single = name
		}
	}
	check := work + "/check"
	if err := os.Mkdir(check, 0o700); err != nil {
		return err
	}
	t, err := c.unpack(ctx, call, s.r.Output, stage, single, s.f, Reading{}, check)
	if err != nil {
		return packing(s.r.Output, err)
	}
	for _, m := range t.members {
		from, known := s.members[m.name]
		if !known || from.kind != m.kind || from.target != m.target {
			return errShape(m.name, "the archive holds a member that differs from its source")
		}
		if m.kind == KindFile {
			if err := sameContent(from.path, m.path); err != nil {
				return err
			}
		}
	}
	left := len(s.members) - len(t.members)
	if left < 0 || (left > 0 && !s.r.Gitignore) {
		return errShape(s.r.Output, "the archive does not hold each input")
	}
	res.Totals, res.Skipped = t.Totals, s.skipped+left
	return nil
}

func sameContent(source, copied string) error {
	a, err := digest(source)
	if err != nil {
		return err
	}
	b, err := digest(copied)
	if err == nil && !slices.Equal(a, b) {
		err = errShape(source, "the archive holds other bytes than its source")
	}
	return err
}

func digest(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return h.Sum(nil), err
}

// move renames a private file, or copies it when the output lies on another file system.
func move(from, to string) error {
	// stagedreplace: The producer gets a private stage. Snapshot the requested output before probing and check it before publication.
	if os.Rename(from, to) == nil {
		return nil
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}
