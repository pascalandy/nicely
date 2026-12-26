package client

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Target names the files that a call writes. Range is empty without --save-range.
type Target struct {
	Output, Range string
	DryRun, Force bool
	// Confirmed holds the paths that the person allowed to replace in the terminal.
	Confirmed []string

	before map[string]os.FileInfo
}

func (t Target) file(path string) platform.FileOutput {
	return platform.FileOutput{Path: path, Replace: t.Force || slices.Contains(t.Confirmed, path)}
}

func (t Target) paths() []string {
	if t.Range == "" {
		return []string{t.Output}
	}
	return []string{t.Output, t.Range}
}

// Replaces reports whether the call replaces a file.
func (t Target) Replaces(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// free refuses an output that is an input, a place that cannot hold a file, or an occupied path.
func (t *Target) free(inputs ...string) error {
	t.before = map[string]os.FileInfo{}
	for _, path := range t.paths() {
		t.before[path], _ = os.Lstat(path)
	}
	if t.Range != "" && platform.CheckDistinctPaths(t.Output, t.Range) != nil {
		return usage("range_path", "--save-range names the output")
	}
	for _, path := range t.paths() {
		for _, input := range inputs {
			if err := platform.CheckDistinctPaths(input, path); err != nil {
				return usage("output", "%s and %s: %s", input, path, err)
			}
		}
	}
	for _, path := range t.paths() {
		err := mapOutput(path, t.file(path).Check())
		var occupied *OverwriteError
		if err != nil && !errors.As(err, &occupied) {
			return usage("output", "%s", err)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// publish refuses to replace a file that changed since free looked at it. FileOutput watches the path only from its own start.
func (t Target) publish(path string, produce func(string) error, verify func(io.Reader) error) (int64, error) {
	size, err := t.file(path).Publish(func(stage string) error {
		before := t.before[path]
		now, err := os.Lstat(path)
		same := err != nil && before == nil
		if err == nil && before != nil {
			same = os.SameFile(now, before) && now.Size() == before.Size() && now.ModTime().Equal(before.ModTime()) && now.Mode() == before.Mode()
		}
		if !same {
			return platform.ErrOutputChanged
		}
		return produce(stage)
	}, verify)
	return size, mapOutput(path, err)
}

// job makes the files at private paths, then reads each one whole.
type job struct {
	run          func(output, ranges string) error
	verify       func(io.Reader) error
	verifyRanges func(io.Reader) error
}

func verifyFile(path string, verify func(io.Reader) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return verify(file)
}

// write publishes the checked files, and gives the size of the output. A dry run makes and checks the same files,
// then deletes them. The sound appears before its check values, and both compare their paths with the start of the call.
func (t Target) write(j job) (size int64, err error) {
	if t.DryRun {
		return t.rehearse(j)
	}
	if t.Range == "" {
		return t.publish(t.Output, func(stage string) error { return j.run(stage, "") }, j.verify)
	}
	_, err = t.publish(t.Range, func(ranges string) (err error) {
		size, err = t.publish(t.Output, func(stage string) error { return j.run(stage, ranges) }, func(r io.Reader) error {
			if err := j.verify(r); err != nil {
				return err
			}
			return verifyFile(ranges, j.verifyRanges)
		})
		return err
	}, j.verifyRanges)
	return size, err
}

func (t Target) rehearse(j job) (int64, error) {
	dir, err := os.MkdirTemp("", "ncly-opustools-")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage, ranges := filepath.Join(dir, "result"+strings.ToLower(filepath.Ext(t.Output))), ""
	if t.Range != "" {
		ranges = filepath.Join(dir, "ranges")
	}
	if err := j.run(stage, ranges); err != nil {
		return 0, err
	}
	if err := verifyFile(stage, j.verify); err != nil {
		return 0, err
	}
	if ranges != "" {
		if err := verifyFile(ranges, j.verifyRanges); err != nil {
			return 0, err
		}
	}
	info, err := os.Stat(stage)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}
