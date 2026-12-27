package client

import (
	"bytes"
	"crypto/sha256"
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

// Target is one file or one folder to publish.
type Target struct {
	BeforeProbe   func() error // Check the file as it was before the program reported its version.
	Path          string
	Force, DryRun bool
	// was is the file at the path before the work, which is the one that the caller allows to replace.
	was os.FileInfo
}

// NewTarget looks at the path before the work starts.
func NewTarget(path string, force, dry bool) Target {
	was, err := os.Lstat(path)
	if err != nil {
		was = nil
	}
	return Target{Path: path, Force: force, DryRun: dry, was: was}
}

// unchanged refuses to replace a file that another program wrote between the start of the command and Publish.
func (t Target) unchanged() error {
	if t.was == nil {
		return nil
	}
	now, err := os.Lstat(t.Path)
	if err != nil || !platform.Unchanged(t.was, now) {
		return platform.ErrOutputChanged
	}
	return nil
}

// Written says what a write did, or would do in a dry run.
// Doc describes a new PDF. Before and Repaired describe its first source.
type Written struct {
	Output    string
	Bytes     int64
	Overwrite bool
	Doc       Doc
	First     Size
	Before    Doc
	Facts     Facts
}

// Facts holds the numbers and the switches that one job adds to an answer.
type Facts map[string]any

// check refuses an output before the work.
func (t Target) check(protected ...string) (platform.FileOutput, bool, error) {
	out := platform.FileOutput{Path: t.Path, Replace: t.Force}
	for _, path := range protected {
		if err := platform.CheckDistinctPaths(path, t.Path); err != nil {
			return out, false, outputError(t.Path, err)
		}
	}
	if err := out.Check(); err != nil {
		return out, false, outputError(t.Path, err)
	}
	if t.Force && t.BeforeProbe != nil && t.BeforeProbe() != nil {
		return out, false, fail(CodeOutputConflict, t.Path)
	}
	// A file that came after the start of the work is not the one that the caller allows to replace.
	out.Replace = t.was != nil
	return out, t.was != nil, nil
}

// publish runs the work, which makes and checks a private file and gives its path. Then it copies that file to its place.
// The work runs inside Publish, so the SDK sees each change of the old file since its start.
func publish(out platform.FileOutput, t Target, work func() (string, error)) (int64, error) {
	var want []byte
	n, err := out.Publish(func(stage string) error {
		from, err := work()
		if err != nil {
			return err
		}
		src, err := os.Open(from)
		if err != nil {
			return err
		}
		defer func() { _ = src.Close() }()
		dst, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(io.MultiWriter(dst, h), src)
		want = h.Sum(nil)
		return errors.Join(err, dst.Close())
	}, func(r io.Reader) error {
		h := sha256.New()
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if !bytes.Equal(h.Sum(nil), want) {
			return broken("copy of the output")
		}
		// This is the last step before the replacement, so another program has the least time to write between them.
		return t.unchanged()
	})
	if t.Force && errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	if err != nil {
		return 0, outputError(out.Path, err)
	}
	return n, nil
}

// checkEnd refuses a new PDF without its first or its last line. pdfcpu itself repairs such a file and exits 0.
func checkEnd(path string) error {
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimRight(data, "\r\n"), []byte("%%EOF")) {
		return broken("end of the new PDF")
	}
	return nil
}

// inspect reads a new PDF back. A failure is never the fault of the user.
func (c *Client) inspect(path string, auth ...string) (Doc, error) {
	if err := checkEnd(path); err != nil {
		return Doc{}, err
	}
	d, err := c.open(path, path, auth)
	var outcome *OutcomeError
	switch {
	case errors.As(err, &outcome):
		return d, err
	case err != nil || d.Repaired:
		return d, broken("structure of the new PDF")
	}
	return d, nil
}

// newPDF runs produce on a private file, reads the result back, and publishes it unless this is a dry run.
// A dry run does the whole work in private, so it refuses what a run refuses.
func (c *Client) newPDF(t Target, protected []string, auth []string, produce func(out string) error, verify func(w *Written) error) (Written, error) {
	w := Written{Output: t.Path, Facts: Facts{}}
	out, overwrite, err := t.check(append(slices.Clone(protected), c.inputs...)...)
	w.Overwrite = overwrite
	if err != nil {
		return w, err
	}
	dir, err := c.folder()
	if err != nil {
		return w, err
	}
	private := filepath.Join(dir, "out.pdf")
	work := func() error {
		if err := produce(private); err != nil {
			return err
		}
		if w.Doc, err = c.inspect(private, auth...); err != nil {
			return err
		}
		pages, err := c.pages(w.Doc)
		if err != nil {
			return err
		}
		w.First = pages[0].box("media").size()
		return verify(&w)
	}
	if t.DryRun {
		return w, work()
	}
	w.Bytes, err = publish(out, t, func() (string, error) { return private, work() })
	return w, err
}

// files lists a private folder that pdfcpu filled, by name. It leaves out empty files, such as the content of a blank page.
func files(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, broken(err.Error())
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil, broken("files of pdfcpu")
		}
		if info.Size() == 0 {
			continue
		}
		names = append(names, e.Name())
	}
	return names, nil
}

// checkFolder refuses a folder that cannot take new files. A missing folder needs an existing parent.
func checkFolder(folder string) error {
	info, err := os.Stat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		dir, _ := filepath.Split(strings.TrimRight(folder, "/"))
		if parent, err := os.Stat(dir + "."); folder != "" && err == nil && parent.IsDir() {
			return nil
		}
		return usage("folder", folder)
	}
	if err != nil {
		return outputError(folder, err)
	}
	if !info.IsDir() {
		return fail(CodeOutputExists, folder)
	}
	return nil
}

// fill publishes the files of a private folder. It replaces no file, and a failure takes back what it published.
func fill(folder, private string, names []string, dry bool) (total int64, err error) {
	base := strings.TrimRight(folder, "/") + "/"
	for _, name := range names {
		if _, err := os.Lstat(base + name); err == nil {
			return 0, fail(CodeOutputExists, base+name)
		}
		info, err := os.Stat(filepath.Join(private, name))
		if err != nil {
			return 0, broken(err.Error())
		}
		total += info.Size()
	}
	if dry {
		return total, nil
	}
	made := os.Mkdir(folder, 0o777) == nil
	var published []string
	defer func() {
		if err == nil {
			return
		}
		for _, path := range slices.Backward(published) {
			_ = os.Remove(path)
		}
		if made {
			_ = os.Remove(folder)
		}
	}()
	for _, name := range names {
		out := platform.FileOutput{Path: base + name}
		if _, err := publish(out, Target{}, func() (string, error) { return filepath.Join(private, name), nil }); err != nil {
			return 0, recode(err, contract.ConfirmationRequired, CodeOutputExists, base+name)
		}
		published = append(published, base+name)
	}
	return total, nil
}
