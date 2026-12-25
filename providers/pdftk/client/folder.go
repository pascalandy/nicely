package client

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Files describes the files of a call that writes into a folder.
type Files struct {
	Names      []string
	Bytes      int64
	Pages      int
	Lost       int
	Restricted bool
}

// Folder is an existing folder. No file in it is ever replaced.
type Folder struct {
	Path   string
	DryRun bool
}

func (f Folder) prepare(input string) error {
	if err := checkInputs(input); err != nil {
		return err
	}
	if info, err := os.Stat(f.Path); err != nil || !info.IsDir() {
		return usage("folder", f.Path)
	}
	return nil
}

func (f Folder) join(name string) string { return strings.TrimSuffix(f.Path, "/") + "/" + name }

// publish gives produce a private folder, which returns the name of each stage file and its public name.
// It links each file, so an occupied name fails. A failure takes back the files that this call published.
func (f Folder) publish(produce func(dir string) (stage, names []string, err error)) (Files, error) {
	var out Files
	collect := func(dir string) ([]string, error) {
		stage, names, err := produce(dir)
		if err != nil {
			return nil, err
		}
		for i, name := range names {
			if _, err := os.Lstat(f.join(name)); !errors.Is(err, fs.ErrNotExist) {
				return nil, fail(CodeOutputExists, f.join(name))
			}
			info, err := os.Lstat(filepath.Join(dir, stage[i]))
			if err != nil || !info.Mode().IsRegular() {
				return nil, broken("pdftk wrote no regular file")
			}
			out.Bytes += info.Size()
		}
		out.Names = names
		return stage, nil
	}
	if f.DryRun {
		err := scratch(func(dir string) error { _, err := collect(dir); return err })
		return out, err
	}
	root, err := os.OpenRoot(f.Path)
	if err != nil {
		return out, usage("folder", f.Path)
	}
	defer func() { _ = root.Close() }()
	private := ".ncly-" + rand.Text()
	if err := root.Mkdir(private, 0o700); err != nil {
		return out, usage("folder", f.Path)
	}
	defer func() { _ = root.RemoveAll(private) }()
	stage, err := collect(f.join(private))
	if err != nil {
		return out, err
	}
	for i, name := range out.Names {
		if err := root.Link(private+"/"+stage[i], name); err != nil {
			for _, done := range out.Names[:i] {
				_ = root.Remove(done)
			}
			if errors.Is(err, fs.ErrExist) {
				return out, fail(CodeOutputExists, f.join(name))
			}
			return out, usage("folder", f.join(name))
		}
	}
	return out, nil
}

var (
	patternShape = regexp.MustCompile(`^[^/%[:cntrl:]]*%(?:0[1-9])?d[^/%[:cntrl:]]*$`)
	pageShape    = regexp.MustCompile(`^(?:[0-9]+|end)$`)
)

// Burst saves each page as its own file. Pattern names them, such as page_%02d.pdf.
func (c *Client) Burst(f Folder, input, pattern string) (Files, error) {
	if !patternShape.MatchString(pattern) || strings.HasPrefix(pattern, ".") {
		return Files{}, usage("pattern", pattern)
	}
	// pdftk reads its whole output path as a pattern, and has no way to escape a percent sign.
	if strings.Contains(f.Path, "%") {
		return Files{}, usage("percent", f.Path)
	}
	if err := f.prepare(input); err != nil {
		return Files{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Files{}, err
	}
	out, err := f.publish(func(dir string) (stage, names []string, err error) {
		if err := c.produce(dir+"/%d.pdf", append(inputs(input), "burst")...); err != nil {
			return nil, nil, err
		}
		paths := make([]string, len(before.Pages))
		for i := range before.Pages {
			stage, names = append(stage, fmt.Sprintf("%d.pdf", i+1)), append(names, fmt.Sprintf(pattern, i+1))
			paths[i] = filepath.Join(dir, stage[i])
			if data, err := os.ReadFile(paths[i]); err != nil || !pdfFormat.whole(data) {
				return nil, nil, broken("pdftk wrote an incomplete page")
			}
		}
		// One joined copy lets pdftk read every page in one more run.
		_, _, err = c.write(filepath.Join(dir, "joined"), before.Pages, append(inputs(paths...), "cat")...)
		return stage, names, err
	})
	out.Pages, out.Restricted = len(before.Pages), before.Restricted
	return out, err
}

// unpacked saves the attachments of a document in dir, and returns their names.
func (c *Client) unpacked(input, dir string) ([]string, error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, broken("no private folder")
	}
	if err := c.produce(dir, append(inputs(input), "unpack_files")...); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, broken("no private folder")
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

// Unpack saves the attachments of a document. pdftk keeps one of two files with the same name,
// so Lost counts the file records of the document that gave no file.
func (c *Client) Unpack(f Folder, input string) (Files, error) {
	if err := f.prepare(input); err != nil {
		return Files{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Files{}, err
	}
	lost := 0
	out, err := f.publish(func(dir string) (stage, names []string, err error) {
		_, facts, err := c.write(filepath.Join(dir, "copy"), before.Pages, inputs(input)...)
		if err != nil {
			return nil, nil, err
		}
		names, err = c.unpacked(input, filepath.Join(dir, "files"))
		for _, name := range names {
			stage = append(stage, "files/"+name)
		}
		lost = max(0, facts.Attached-len(names))
		return stage, names, err
	})
	out.Pages, out.Lost, out.Restricted = len(before.Pages), lost, before.Restricted
	return out, err
}

// Attach adds files to a document, or to one page. Page is a number, end, or empty.
func (c *Client) Attach(t Target, input string, files []string, page, relation string) (Document, error) {
	if err := t.prepare(append([]string{input}, files...)...); err != nil {
		return Document{}, err
	}
	before, err := c.report(input)
	if err != nil {
		return Document{}, err
	}
	args := append(inputs(input), "attach_files")
	names := map[string]string{}
	for _, path := range files {
		name := filepath.Base(path)
		if names[name] != "" {
			return Document{}, fail(CodeAttachmentConflict, path)
		}
		names[name] = path
		args = append(args, local(path))
	}
	if page != "" {
		if !pageShape.MatchString(page) || pageNumber(page, len(before.Pages)) == 0 {
			return Document{}, usage("page", page)
		}
		args = append(args, "to_page", page)
	}
	if relation != "" {
		args = append(args, "relation", relation)
	}
	return c.document(t, before, func(stage string, d *Document) error {
		old, err := c.unpacked(input, stage+"-old")
		if err != nil {
			return err
		}
		for _, name := range old {
			if names[name] != "" {
				return fail(CodeAttachmentConflict, names[name])
			}
		}
		_, facts, err := c.write(stage, before.Pages, args...)
		if err != nil {
			return err
		}
		got, err := c.unpacked(stage, stage+"-new")
		if err != nil || len(got) != len(old)+len(names) {
			return broken("the file misses an attachment")
		}
		for name, path := range names {
			if !sameFile(path, filepath.Join(stage+"-new", name)) {
				return broken("an attachment differs from its file")
			}
		}
		if relation != "" && !related(stage, relation) {
			return broken("pdftk did not set the relation")
		}
		facts.Attached = len(got)
		d.Facts = facts
		return nil
	})
}

func sameFile(a, b string) bool {
	x, err1 := os.ReadFile(a)
	y, err2 := os.ReadFile(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

func related(path, relation string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(relationship.FindAllSubmatch(data, -1), func(m [][]byte) bool { return string(m[1]) == relation })
}
