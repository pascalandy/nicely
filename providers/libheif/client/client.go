// Package client runs heif-dec through sdk/wrap in a private folder, and checks each file before its publication.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "heif-dec"
	// itemFile is the name that heif-dec gives to an embedded item in the current folder.
	itemFile = "mime-item.data"
)

// Client holds the manifest that declares heif-dec.
type Client struct{ Manifest []byte }

// Request describes one call. Verb is the last word of the command.
type Request struct {
	Options
	Verb, Input, Output string
	// Type is the content type of an embedded item.
	Type          string
	DryRun, Force bool
	// Confirm asks before the replacement of one file. Its error stops the call.
	Confirm func(path string) error
}

// File is one checked file. Path is its place after the publication.
type File struct {
	Path  string
	Bytes int64
	Picture
	staged   string
	sum      [32]byte
	replaces bool
}

// Result describes the published files, or the plan of a dry run.
type Result struct {
	Files  []File
	Format string
	losses
}

// Replaced counts the files that already exist.
func (r Result) Replaced() (count int) {
	for _, f := range r.Files {
		if f.replaces {
			count++
		}
	}
	return count
}

// Bytes is the size of all files.
func (r Result) Bytes() (total int64) {
	for _, f := range r.Files {
		total += f.Bytes
	}
	return total
}

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: program, Args: args, Manifest: c.Manifest, Env: map[string]string{
		"LC_ALL": "C", "LIBHEIF_SECURITY_LIMITS": "",
	}}
}

func (r Request) prepare() (layout, error) {
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return layout{}, invalid("input", "%s", err)
	}
	l, err := r.layout()
	if err != nil {
		return l, err
	}
	// An existing file can stay when the call gives numbered names, so only the folder and the kind matter here.
	if err := (platform.FileOutput{Path: r.Output, Replace: true}).Check(); err != nil {
		return l, invalid("output", "%s", err)
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return l, invalid("output", "%s", err)
	}
	return l, nil
}

// Write decodes the input into a private folder, checks every file, then publishes them all.
// A dry run stops before the publication.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	l, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	if _, problem := wrap.Check(ctx, call, c.program()); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	if err := checkBoxes(r.Input); err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp("", "ncly-libheif-")
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if dir, err = filepath.Abs(dir); err != nil {
		return Result{}, err
	}
	before, err := r.neighbors()
	if err != nil {
		return Result{}, err
	}
	res := Result{Format: l.format}
	if res.Files, res.losses, err = c.decode(ctx, call, r, l, dir); err != nil {
		return res, err
	}
	for i := range res.Files {
		if err := r.allow(&res.Files[i], before); err != nil {
			return res, err
		}
	}
	if r.DryRun {
		return res, nil
	}
	for i, f := range res.Files {
		if err := f.publish(r.Force || f.replaces); err != nil {
			return res, mapOutput(f.Path, err, i > 0)
		}
	}
	return res, nil
}

// decode runs heif-dec and gives the checked files of the job, in the order of the log.
func (c Client) decode(ctx context.Context, call provider.Call, r Request, l layout, dir string) ([]File, losses, error) {
	log := logReader{dir: dir}
	args := append(slices.Clone(l.args), "--", platform.FileArg(r.Input), filepath.Join(dir, stem+"."+l.stage))
	run := func(p wrap.Program) (ended wrap.Ended, err error) {
		p.Stdout = &log
		ended, problem := wrap.Exec(ctx, call, p)
		if problem != nil {
			return ended, &WrapError{*problem}
		}
		return ended, nil
	}
	var ended wrap.Ended
	var err error
	if r.Verb == "item" {
		if args[len(args)-2], err = absolute(r.Input); err != nil {
			return nil, losses{}, err
		}
		err = inFolder(dir, func() (err error) { ended, err = run(c.program(args...)); return err })
	} else {
		ended, err = run(c.program(args...))
	}
	if err != nil {
		return nil, losses{}, err
	}
	lost, err := mapStderr(r.Input, l.format, ended)
	if err != nil {
		return nil, lost, err
	}
	names, err := log.names(dir, r.Verb)
	if err != nil {
		return nil, lost, err
	}
	if len(names) == 0 {
		return nil, lost, &PartError{r.Input, r.Verb}
	}
	files := make([]File, len(names))
	for i, name := range names {
		if files[i], err = l.check(r, filepath.Join(dir, name)); err != nil {
			return nil, lost, err
		}
	}
	return files, lost, nil
}

// neighbors gives the files that stand beside the output before the decoding, whose numbered names are unknown then.
func (r Request) neighbors() (map[string]fs.FileInfo, error) {
	dir, name := filepath.Split(r.Output)
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	found := map[string]fs.FileInfo{}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), strings.TrimSuffix(name, filepath.Ext(name))) {
			continue
		}
		// A file that vanished meanwhile is no neighbor.
		if info, err := e.Info(); err == nil {
			found[e.Name()] = info
		}
	}
	return found, nil
}

// allow stops at an occupied path that the caller did not allow to replace, and at a file that came during the decoding.
func (r Request) allow(f *File, before map[string]fs.FileInfo) error {
	if err := platform.CheckDistinctPaths(r.Input, f.Path); err != nil {
		return invalid("output", "%s", err)
	}
	err := platform.FileOutput{Path: f.Path}.Check()
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, fs.ErrExist):
		return invalid("output", "%s", err)
	case !r.Force && (r.DryRun || r.Confirm == nil):
		return &OverwriteRequiredError{f.Path}
	case !r.Force:
		if err := r.Confirm(f.Path); err != nil {
			return err
		}
	}
	if info, err := os.Lstat(f.Path); r.Force && (err != nil || before[filepath.Base(f.Path)] == nil || !os.SameFile(info, before[filepath.Base(f.Path)])) {
		return &ConflictError{f.Path}
	}
	f.replaces = true
	return nil
}

var folder sync.Mutex

// inFolder runs heif-dec with another current folder, because the name of an embedded item is fixed.
func inFolder(dir string, run func() error) error {
	folder.Lock()
	defer folder.Unlock()
	back, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return errors.Join(run(), os.Chdir(back))
}

// absolute keeps the meaning of a link before "..", which filepath.Abs would lose.
func absolute(path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}
	dir, err := os.Getwd()
	return strings.TrimSuffix(dir, "/") + "/" + path, err
}
