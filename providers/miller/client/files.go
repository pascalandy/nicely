package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Check reads every record of the files, and returns the warnings of Miller about empty field names.
func (c Client) Check(ctx context.Context, call provider.Call, r Request) ([]string, error) {
	p, err := c.prepare(ctx, call, r)
	if err != nil {
		return nil, err
	}
	end, err := c.exec(ctx, call, c.program(p.args("jsonl", nil), p.input(), nil))
	if err != nil {
		return nil, err
	}
	if end.Exit != 0 {
		return nil, failure(r.Verb.Name, p.files(), end.Stderr)
	}
	findings := []string{}
	for line := range strings.Lines(string(end.Stderr)) {
		text, ok := strings.CutPrefix(strings.TrimSpace(line), "mlr: warning: ")
		if !ok {
			return nil, drift(line)
		}
		findings = append(findings, text)
	}
	return findings, nil
}

// File is one file of a split.
type File struct {
	Path  string
	Bytes int64
}

// SplitResult holds the files in the order of their names. Published counts those that reached their path.
type SplitResult struct {
	Files     []File
	Published int
	Overwrite bool
}

// Split writes the records to several files. It makes them all in a private folder first.
// allow asks before it replaces a file, and is nil when nobody can answer.
func (c Client) Split(ctx context.Context, call provider.Call, r Request, allow func(string) error) (SplitResult, error) {
	var res SplitResult
	folder, prefix := r.Flags["output-dir"], r.Flags["prefix"]
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return res, c.refuse(ctx, call, usage("output", folder))
	}
	if strings.ContainsAny(prefix, "/\x00") {
		return res, c.refuse(ctx, call, usage("output", prefix))
	}
	p, err := c.prepare(ctx, call, r)
	if err != nil {
		return res, err
	}
	private, err := os.MkdirTemp("", "ncly-miller-")
	if err != nil {
		return res, drift(err.Error())
	}
	defer func() { _ = os.RemoveAll(private) }()
	copies, err := os.MkdirTemp("", "ncly-miller-")
	if err != nil {
		return res, drift(err.Error())
	}
	defer func() { _ = os.RemoveAll(copies) }()
	if err := c.copyParts(ctx, call, p, copies); err != nil {
		return res, err
	}
	if _, err := c.answer(ctx, call, p, append(formatOption("o", p.to), "--folder", private)); err != nil {
		return res, err
	}
	if err := res.collect(p, private, folder); err != nil {
		return res, err
	}
	if err := c.sameParts(ctx, call, p, private, copies); err != nil {
		return res, err
	}
	forced := make([]bool, len(res.Files))
	for i, f := range res.Files {
		if forced[i], err = r.reserve(f.Path, allow); err != nil {
			return res, err
		}
		res.Overwrite = res.Overwrite || forced[i]
	}
	if r.DryRun {
		return res, nil
	}
	return res, res.publish(private, forced)
}

// publish stops at the first failure. Published then tells how many files reached their path.
func (s *SplitResult) publish(private string, forced []bool) error {
	for i, f := range s.Files {
		if err := publish(filepath.Join(private, filepath.Base(f.Path)), f.Path, forced[i]); err != nil {
			return err
		}
		s.Published++
	}
	return nil
}

// collect checks each private file, and gives it a path in the folder of the caller.
func (s *SplitResult) collect(p plan, private, folder string) error {
	entries, err := os.ReadDir(private)
	if err != nil {
		return drift(err.Error())
	}
	if len(entries) == 0 {
		return &Error{Code: CodeEmptyOutput}
	}
	for _, e := range entries {
		f, err := os.Open(filepath.Join(private, e.Name()))
		if err != nil {
			return drift(err.Error())
		}
		info, err := f.Stat()
		if err == nil {
			err = p.verify(f)
		}
		_ = f.Close()
		if err != nil {
			return err
		}
		// Join would clean the folder of the caller, and change a path with a link and "..".
		s.Files = append(s.Files, File{Path: strings.TrimSuffix(folder, "/") + "/" + e.Name(), Bytes: info.Size()})
	}
	return nil
}

// reserve checks one output before any file is published, and tells if it replaces a file.
func (r Request) reserve(path string, allow func(string) error) (bool, error) {
	for _, input := range r.files() {
		if platform.CheckDistinctPaths(input, path) != nil {
			return false, usage("output", path)
		}
	}
	err := platform.FileOutput{Path: path, Replace: r.Force}.Check()
	if err != nil {
		err = outputError(path, err, usage("output", path))
		var occupied *OverwriteError
		if !errors.As(err, &occupied) || r.DryRun || allow == nil {
			return false, err
		}
		return true, allow(path)
	}
	_, statErr := os.Lstat(path)
	return statErr == nil, nil
}

func publish(private, path string, replace bool) error {
	data, err := os.ReadFile(private)
	if err != nil {
		return drift(err.Error())
	}
	_, err = platform.FileOutput{Path: path, Replace: replace}.Publish(
		func(stage string) error { return os.WriteFile(stage, data, 0o600) },
		func(r io.Reader) error {
			copied, err := io.ReadAll(r)
			if err == nil && !bytes.Equal(copied, data) {
				err = io.ErrUnexpectedEOF
			}
			return err
		})
	if err != nil {
		return outputError(path, err, drift(err.Error()))
	}
	return nil
}
