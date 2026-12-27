package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// task is one prepared call: what it reads, what it writes, and the private place of the result.
type task struct {
	job
	Request
	inputs []string
	base   string
	output string
	driver string
	args   []string
	// stage is the private folder of the result, and result is its path there.
	stage, result string
	facts         Facts
	// moved lists the files that leave their old path after the publication.
	moved []File
	// extra lists the files that the flags name.
	extra []flagFile
	// steps holds the words of a pipeline between its read and its write.
	steps []string
	// parts holds the name of each part below the index, and its real path.
	parts [][2]string
	// before holds what stood at the paths of a set of outputs when the work began.
	before map[string]fs.FileInfo
}

// Result holds the published files, or the only folder, and the facts that a second read of the result gave.
type Result struct {
	Output    string
	Files     []File
	Folder    bool
	Published int
	Messages  []string
	Facts     Facts
}

// Bytes adds the sizes of the files.
func (r Result) Bytes() int64 {
	total := int64(0)
	for _, f := range r.Files {
		total += f.Bytes
	}
	return total
}

// Overwrites counts the files that stand at an output path.
func (r Result) Overwrites() int {
	n := 0
	for _, f := range r.Files {
		if f.Replaces {
			n++
		}
	}
	return n
}

// Write makes the whole result privately, reads it back, then publishes it. A dry run stops before the publication.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.declared = c.declare()
	t, err := prepare(r)
	if err != nil {
		return Result{}, err
	}
	res := Result{Output: t.output, Files: []File{{Path: t.output}}, Folder: t.out == folder || t.out == cube}
	if t.Verb == "vsi copy" || t.Verb == "vsi sync" {
		info, err := os.Stat(t.inputs[0])
		if err != nil {
			return Result{}, invalid("input", "%s", err)
		}
		if info.IsDir() != r.on("recursive") {
			return Result{}, invalid("recursive", "--recursive is for a folder, and only for a folder")
		}
		_, missing := os.Lstat(t.output)
		if there, err := os.Stat(t.output); t.Verb == "vsi sync" && r.on("recursive") && missing == nil && (err != nil || !there.IsDir()) {
			return Result{}, invalid("output", "%q is not a folder", t.output)
		}
		// A sync into a new folder is a copy, and one into a folder that exists changes single files.
		res.Folder = info.IsDir() && (t.Verb == "vsi copy" || missing != nil)
	}
	update := t.Verb == "vsi sync" && r.on("recursive") && !res.Folder
	switch {
	case res.Folder:
		err = checkFolder(t.output)
	case !update:
		err = r.reserve(t.reads(), res.Files)
	}
	if err != nil {
		return Result{}, err
	}
	if err := t.watch(update); err != nil {
		return Result{}, err
	}
	first := res.Files[0]
	s, done, err := c.open(ctx, call)
	if err != nil {
		return Result{}, err
	}
	defer done()
	for _, path := range t.reads() {
		s.sidecar(path)
	}
	if err := s.produce(t); err != nil {
		return Result{}, s.judge(err, t.Verb, t.datasets())
	}
	s.losses(t)
	if res.Files, err = t.collect(res.Folder); err != nil {
		return Result{}, err
	}
	res.Messages, res.Facts = s.messages, t.facts
	for i := range res.Files {
		switch {
		case res.Folder:
		case !update && res.Files[i].Path == first.Path:
			// The caller allowed the file that stood there before the work, not one that came since.
			res.Files[i].Replaces, res.Files[i].was, res.Files[i].forced = first.Replaces, first.was, first.forced
		default:
			if t.disturbed(res.Files[i].Path) {
				return Result{}, &ConflictError{res.Files[i].Path}
			}
			if err := r.reserve(t.reads(), res.Files[i:i+1]); err != nil {
				return Result{}, err
			}
		}
	}
	if r.DryRun {
		return res, nil
	}
	if res.Folder {
		if err := publishFolder(t.result, t.output); err != nil {
			return Result{}, err
		}
		res.Published = len(res.Files)
		return res, nil
	}
	for i := range res.Files {
		if err := res.Files[i].publish(); err != nil {
			return res, err
		}
		if platform.HasLinks(res.Files[i].was) {
			for j := i + 1; j < len(res.Files); j++ {
				next := &res.Files[j]
				next.was = platform.AfterReplace(next.Path, next.was, res.Files[i].was)
			}
		}
		res.Published++
	}
	return res, t.leave()
}

func prepare(r Request) (*task, error) {
	j, ok := jobs[r.Verb]
	if !ok {
		return nil, errors.New("unknown command")
	}
	t := &task{job: j, Request: r, facts: Facts{}}
	switch j.shape {
	case one, edited:
		t.inputs, t.output = r.Args[:1], r.Args[1]
	case based:
		t.inputs, t.base, t.output = r.Args[:1], r.Args[1], r.Args[2]
	case many:
		t.output, t.inputs = r.Args[0], r.Args[1:]
	case none:
		t.output = r.Args[0]
	}
	if r.Verb == "raster calc" && len(t.inputs) > 26 {
		return nil, invalid("formula", "%d inputs have no letter each", len(t.inputs))
	}
	var err error
	if t.driver, t.out, err = j.out.format(t.output); err != nil {
		return nil, err
	}
	paths := t.inputs
	if t.base != "" {
		paths = append(slices.Clone(paths), t.base)
	}
	for _, path := range paths {
		if err := checkInput(path, j.folderInput); err != nil {
			return nil, err
		}
	}
	if private := []string{"dataset copy", "dataset rename", "vsi copy", "vsi move", "vsi sync"}; t.copied() != "" || slices.Contains(private, r.Verb) {
		for _, path := range paths {
			if err := settled(path); err != nil {
				return nil, err
			}
		}
	}
	// The copy that gdal changes keeps its format, so its name must say the same one.
	if source := t.copied(); source != "" && extension(source) != extension(t.output) {
		return nil, invalid("same-format", "the output needs the extension %q of the file that it comes from", extension(source))
	}
	// These flags choose the words of the call, and are no options of gdal.
	own := []string{"step", "recursive"}
	if r.Verb == "vector grid" {
		own = append(own, "method")
	}
	var files []flagFile
	if t.args, files, err = r.options(own...); err != nil {
		return nil, err
	}
	t.inputs = slices.Clone(t.inputs)
	t.facts = Facts{}
	if j.check != nil {
		if err := j.check(r, t); err != nil {
			return nil, err
		}
	}
	t.extra = append(t.extra, files...)
	return t, nil
}

func (t *task) copied() string {
	switch t.shape {
	case edited:
		return t.inputs[0]
	case based:
		return t.base
	}
	return ""
}

// reads lists each path that the call only reads.
func (t *task) reads() []string {
	list := t.datasets()
	for _, f := range t.extra {
		if f.text {
			list = append(list, f.path)
		}
	}
	return list
}

// datasets lists the paths that gdal opens as datasets.
func (t *task) datasets() []string {
	list := slices.Clone(t.inputs)
	if t.base != "" {
		list = append(list, t.base)
	}
	for _, f := range t.extra {
		if !f.text {
			list = append(list, f.path)
		}
	}
	return list
}

// words gives the command of gdal. The method of a grid is a command of its own there.
func (t *task) words() []string {
	words := strings.Fields(t.Verb)
	if t.Verb == "vector grid" {
		words = append(words, t.Flags["method"])
	}
	return words
}

// produce runs the job into a private folder, and reads the result back.
func (s *session) produce(t *task) error {
	t.stage = filepath.Join(s.dir, "out")
	if err := os.Mkdir(t.stage, 0o700); err != nil {
		return err
	}
	t.result = filepath.Join(t.stage, filepath.Base(t.output))
	if t.run != nil {
		return t.run(s, t)
	}
	args := slices.Concat(t.words(), t.args)
	if source := t.copied(); source != "" {
		if err := copyTree(source, t.result); err != nil {
			return err
		}
	}
	switch t.shape {
	case edited:
		args = append(args, "--"+t.option+"="+t.result)
	default:
		for i, path := range t.inputs {
			name := ""
			if t.Verb == "raster calc" {
				name = letter(i) + "="
			}
			args = append(args, "--input="+name+local(path))
		}
		args = append(args, "--output="+t.result)
		if t.Verb == "vector partition" {
			// The other scheme makes a folder such as kind=x for each value.
			args = append(args, "--scheme=flat")
		}
		if t.Verb == "raster tile" {
			// A viewer page would load its script from a server.
			args = append(args, "--webviewer=none")
		}
		if t.driver != "" && t.shape != based {
			args = append(args, "--output-format="+t.driver)
		}
		if t.shape != based {
			args = append(args, shapeColumn(t.driver)...)
		}
	}
	if _, err := s.gdal(args...); err != nil {
		return err
	}
	return s.inspect(t)
}

// shapeColumn makes a CSV file keep the shapes, in the column that gdal reads back.
func shapeColumn(driver string) []string {
	if driver != "CSV" {
		return nil
	}
	return []string{"--layer-creation-option=GEOMETRY=AS_WKT", "--layer-creation-option=GEOMETRY_NAME=WKT"}
}

// letter names the inputs of a formula: A, B, and so on.
func letter(i int) string { return string(rune('A' + i)) }
