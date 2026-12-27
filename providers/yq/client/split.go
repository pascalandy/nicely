package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// SplitFile is one file of a split, published or planned.
type SplitFile struct {
	Path     string
	Bytes    int64
	Replaces bool
	Complete bool
	data     []byte
	dest     destination
}

const (
	// slash replaces "/" in a name, so that no name leaves the private folder.
	slash = "\x01"
	// suffix keeps yq from adding its own extension, which is .yml for CSV or TOML.
	suffix = ".ncly"
)

// Split writes each result to its own file in an existing folder.
// It returns the files that reached their path, also with an error.
func (c Client) Split(ctx context.Context, call provider.Call, req Request) ([]SplitFile, error) {
	if err := c.check(ctx, call); err != nil {
		return nil, err
	}
	if info, err := os.Stat(req.Output); err != nil || !info.IsDir() {
		return nil, &UsageError{Hint: "folder", Detail: req.Output}
	}
	from, err := req.source()
	if err != nil {
		return nil, err
	}
	to, err := req.target(from)
	if err != nil {
		return nil, err
	}
	if suffixes[to] == "" {
		return nil, &UsageError{Hint: "split_format", Detail: to}
	}
	s, done, err := c.open(ctx, call, req, to)
	if err != nil {
		return nil, err
	}
	defer done()
	files, err := s.split()
	if err != nil {
		return nil, err
	}
	if err := s.reserve(files); err != nil {
		return nil, err
	}
	if req.DryRun {
		return files, nil
	}
	return publish(files)
}

// publish stops at the first failure, and returns the files that reached their path before it.
func publish(files []SplitFile) ([]SplitFile, error) {
	for i, file := range files {
		if err := file.dest.publish(file.data); err != nil {
			return files[:i], err
		}
		if platform.HasLinks(file.dest.was) {
			for j := i + 1; j < len(files); j++ {
				next := &files[j].dest
				next.was = platform.AfterReplace(next.path, next.was, file.dest.was)
			}
		}
		files[i].Bytes = int64(len(file.data))
	}
	return files, nil
}

// split writes every file in the private folder. A number starts each private name, because yq replaces
// the first of two files with the same name without a warning (sources/yq-experiments.txt, "split").
func (s *session) split() ([]SplitFile, error) {
	if err := s.keepsHCL(); err != nil {
		return nil, err
	}
	want, err := s.results()
	if err != nil {
		return nil, err
	}
	if len(want) == 0 {
		return nil, &EmptyOutputError{}
	}
	name := s.req.Name
	if strings.TrimSpace(name) == "" {
		name = "$index"
	}
	// Alone, the name must parse, so it cannot close the brackets that then puts around it.
	// Its other failures need the data, and the split itself reports them.
	var syntax *InvalidExpressionError
	if _, err := s.run(name, nil); errors.As(err, &syntax) {
		return nil, err
	}
	dir := filepath.Join(s.dir, "split")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, &RuntimeError{Err: err}
	}
	target := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(dir)
	naming := fmt.Sprintf(`"%s/" + ($index | tostring) + "=" + ((%s`+"\n"+`) | tostring | sub("/", "%s")) + "%s"`, target, name, slash, suffix)
	if _, err := s.run(s.written(), s.req.Inputs, append(s.quoted(), "-N", "--split-exp="+naming)...); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	if len(entries) != len(want) {
		return nil, drift("yq gave %d files for %d results", len(entries), len(want))
	}
	files := make([]SplitFile, len(want))
	for _, entry := range entries {
		number, name, _ := strings.Cut(strings.TrimSuffix(entry.Name(), suffix), "=")
		i, err := strconv.Atoi(number)
		if err != nil || i < 0 || i >= len(files) || files[i].data != nil {
			return nil, drift("unexpected file of a split")
		}
		if err := checkName(name); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, &RuntimeError{Err: err}
		}
		if err := admit(s.to, want[i:i+1]); err != nil {
			return nil, err
		}
		complete, err := s.verify(data, want[i:i+1])
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(filepath.Ext(name), suffixes[s.to]) {
			name += suffixes[s.to]
		}
		files[i] = SplitFile{Path: strings.TrimSuffix(s.req.Output, "/") + "/" + name, Complete: complete, data: data}
	}
	return files, nil
}

func checkName(name string) error {
	switch {
	case name == "":
		return &ExpressionFailedError{Detail: "a file name is empty"}
	case strings.Contains(name, slash) || strings.ContainsFunc(name, unicode.IsControl):
		return &ExpressionFailedError{Detail: "a file name holds a slash or a control character"}
	}
	return nil
}

// reserve checks every output before the first one is published.
func (s *session) reserve(files []SplitFile) error {
	seen := map[string]bool{}
	for i := range files {
		path := files[i].Path
		if seen[path] {
			return &ExpressionFailedError{Detail: "two results have the file name " + filepath.Base(path)}
		}
		seen[path] = true
		if platform.CheckDistinctPaths(first(s.req.Inputs), path) != nil {
			return &UsageError{Hint: "output", Detail: path}
		}
	}
	for i := range files {
		dest, err := s.req.reserve(files[i].Path)
		if err != nil {
			return err
		}
		files[i].dest, files[i].Replaces = dest, dest.was != nil
	}
	return nil
}
