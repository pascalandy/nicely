package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// output is one checked private file and its destination.
type output struct{ private, dest string }

// writeFolder makes all files in the private folder, checks each destination, and then publishes them one by one.
func (j *job) writeFolder() (Result, error) {
	folder := j.req.Args["folder"]
	info, err := os.Stat(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return Result{}, &UsageError{Hint: "folder", Detail: folder}
	}
	missing := err != nil
	if missing {
		if parent, err := os.Stat(filepath.Dir(folder)); err != nil || !parent.IsDir() {
			return Result{}, &UsageError{Hint: "folder", Detail: folder}
		}
	}
	res := Result{Data: map[string]any{"folder": folder}}
	files, err := j.fill(&res)
	if err != nil {
		return Result{}, err
	}
	names := []string{}
	for i, f := range files {
		files[i].dest = filepath.Join(folder, filepath.Base(f.dest))
		names = append(names, filepath.Base(f.dest))
		if missing {
			continue
		}
		for _, input := range j.files() {
			if original, ok := j.staged[input]; ok {
				input = original
			}
			if platform.CheckDistinctPaths(input, files[i].dest) != nil {
				return Result{}, &UsageError{Hint: "folder", Detail: files[i].dest}
			}
		}
		if err := outputError(files[i].dest, platform.FileOutput{Path: files[i].dest, Replace: j.req.Force}.Check()); err != nil {
			return Result{}, err
		}
		if _, err := os.Lstat(files[i].dest); err == nil {
			res.Overwrite = true
		}
	}
	res.Files = names
	res.Data["files"], res.Data["file_count"] = names, len(names)
	if j.req.DryRun {
		return res, nil
	}
	if missing {
		if err := os.Mkdir(folder, 0o777); err != nil {
			return Result{}, &PermissionDeniedError{Path: folder}
		}
	}
	for _, f := range files {
		size, err := publish(f.private, f.dest, j.req.Force)
		if err != nil {
			return Result{}, err
		}
		res.Bytes += size
	}
	res.Data["bytes_written"] = res.Bytes
	return res, nil
}

// fill runs qsv and lists the files that it made.
func (j *job) fill(res *Result) ([]output, error) {
	if j.op.Kind == ValidSplit {
		return j.splitValid(res)
	}
	if j.req.Flags["kb-size"] != "" {
		if _, err := j.exec(j.program([]string{"index", "--", j.req.Args["in"]})); err != nil {
			return nil, err
		}
	}
	if _, err := j.start(); err != nil {
		return nil, err
	}
	var files []output
	seen := map[string]bool{}
	err := filepath.WalkDir(j.ws.path("out"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() || seen[d.Name()] {
			return errors.New("qsv wrote an unexpected entry")
		}
		seen[d.Name()] = true
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() == 0 {
			return &EmptyOutputError{}
		}
		if j.csvParts() {
			if _, err := j.csvFile(path, true); err != nil {
				return err
			}
		}
		files = append(files, output{path, d.Name()})
		return nil
	})
	var empty *EmptyOutputError
	switch {
	case errors.As(err, &empty):
		return nil, empty
	case err != nil:
		return nil, &RuntimeError{Detail: err.Error()}
	case len(files) == 0:
		return nil, &EmptyOutputError{}
	}
	return files, nil
}

// csvParts reports that each file of the folder is CSV, and not the text of a template.
func (j *job) csvParts() bool { return !strings.HasPrefix(j.op.Call, "template") }
