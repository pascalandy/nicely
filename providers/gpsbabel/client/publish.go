package client

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Consent says whether a call may replace a file. Ask puts the question to a human, and is nil without one.
type Consent struct {
	Force bool
	Ask   func(path string) error
}

// file is one result in the private folder, with the path that it gets.
type file struct{ from, to string }

// target knows the files that an output can replace, as they were before the work.
// One output can be several files. Their names all start with its own name, without the extension.
type target struct {
	consent Consent
	dry     bool
	was     map[string]os.FileInfo
	allowed []string
}

func newTarget(output string, consent Consent, dry bool) *target {
	t := &target{consent: consent, dry: dry, was: map[string]os.FileInfo{}}
	dir, name := filepath.Split(output)
	// A folder that cannot be read fails later, with the code of its cause.
	// The path stays as it is, because a link before ".." names another folder than its cleaned form.
	entries, _ := os.ReadDir(dir + ".")
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), strings.TrimSuffix(name, filepath.Ext(name))) {
			if info, err := entry.Info(); err == nil {
				t.was[dir+entry.Name()] = info
			}
		}
	}
	return t
}

// changed tells whether another program wrote the file since the start of the work.
func (t *target) changed(path string) bool {
	was, now := t.was[path], os.FileInfo(nil)
	now, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	return err != nil || was == nil || !os.SameFile(was, now) || was.Mode() != now.Mode() || was.Size() != now.Size() || !was.ModTime().Equal(now.ModTime())
}

// check looks at every output before the first publication. It gives the number of files to replace.
func (t *target) check(files []file, inputs []string) (int64, error) {
	replaced := int64(0)
	for i, f := range files {
		others := slices.Clone(inputs)
		for _, other := range files[:i] {
			others = append(others, other.to)
		}
		for _, other := range others {
			if err := platform.CheckDistinctPaths(f.to, other); err != nil {
				return 0, usage("output", err.Error())
			}
		}
		if err := t.permit(f.to); err != nil {
			return 0, err
		}
		if slices.Contains(t.allowed, f.to) {
			replaced++
		}
	}
	return replaced, nil
}

// permit allows the replacement of a file with --force, or after the yes of a human.
func (t *target) permit(path string) error {
	err := platform.FileOutput{Path: path}.Check()
	if err == nil {
		return nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return outputError(path, err, usage("output", err.Error()))
	}
	switch {
	case t.consent.Force && !t.dry && t.changed(path):
		return &Refusal{Code: CodeOutputConflict, Path: path, Err: platform.ErrOutputChanged}
	case t.consent.Force:
	case t.consent.Ask != nil && !t.dry:
		// The human answers about the file as it is now.
		info, statErr := os.Lstat(path)
		if err := t.consent.Ask(path); err != nil {
			return err
		}
		if statErr == nil {
			t.was[path] = info
		}
	default:
		return &Refusal{Code: contract.ConfirmationRequired, Path: path, Err: err}
	}
	if err := (platform.FileOutput{Path: path, Replace: true}).Check(); err != nil {
		return outputError(path, err, usage("output", err.Error()))
	}
	t.allowed = append(t.allowed, path)
	return nil
}

// publish gives each checked result its name. It gives the number of bytes.
func (t *target) publish(files []file) (int64, error) {
	var total int64
	for _, f := range files {
		want, err := os.ReadFile(f.from)
		if err != nil {
			return total, failed(err)
		}
		out := platform.FileOutput{Path: f.to, Replace: slices.Contains(t.allowed, f.to)}
		size, err := out.Publish(func(stage string) error {
			return os.WriteFile(stage, want, 0o600)
		}, func(r io.Reader) error {
			got, err := io.ReadAll(r)
			if err == nil && string(got) != string(want) {
				err = errors.New("the published copy differs")
			}
			// This is the last step before the replacement, so another program has the least time to write between them.
			if err == nil && out.Replace && t.changed(f.to) {
				err = platform.ErrOutputChanged
			}
			return err
		})
		if err != nil {
			return total, outputError(f.to, err, failed(err))
		}
		total += size
	}
	return total, nil
}
