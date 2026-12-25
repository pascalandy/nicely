package client

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Attachments lists the embedded files of a PDF.
func (c *Client) Attachments(path string) ([]Attachment, error) {
	d, err := c.Open(path)
	return d.Info.Attachments, err
}

func (d Doc) attached(name string) bool {
	return slices.ContainsFunc(d.Info.Attachments, func(a Attachment) bool { return a.Name == name })
}

// attached opens a PDF and checks that each name is one of its files. Without a name, it needs at least one file.
func (c *Client) attached(path string, names []string) (Doc, error) {
	d, err := c.Open(path)
	if err != nil {
		return d, err
	}
	for _, name := range names {
		if !d.attached(name) {
			return d, fail(CodeItemNotFound, name)
		}
	}
	if len(d.Info.Attachments) == 0 {
		return d, fail(CodeNothingFound, path)
	}
	return d, nil
}

// inPlace runs a command that changes its own input on a private copy, which becomes the new PDF.
func (c *Client) inPlace(t Target, d Doc, protected []string, command []string, operands []string, verify func(w *Written) error) (Written, error) {
	return c.newPDF(t, append([]string{d.Path}, protected...), nil, func(out string) error {
		data, err := os.ReadFile(d.link)
		if err != nil {
			return broken(err.Error())
		}
		if err := os.WriteFile(out, data, 0o600); err != nil {
			return broken(err.Error())
		}
		_, err = c.must(d.Path, line(command, nil, append([]string{out}, operands...)...)...)
		return err
	}, func(w *Written) error {
		w.Before = d
		w.Facts["entries_before"], w.Facts["entries_after"] = len(d.Info.Attachments), len(w.Doc.Info.Attachments)
		if err := samePages(w); err != nil {
			return err
		}
		return verify(w)
	})
}

// Attach embeds files, then takes them out again and compares each byte. The command is attachments or portfolio.
func (c *Client) Attach(e Edit, command string, paths []string) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	var links, names []string
	for _, path := range paths {
		link, err := c.stage(path, "")
		if err != nil {
			return Written{}, err
		}
		name := filepath.Base(link)
		if strings.ContainsAny(filepath.Base(path), ",*") {
			return Written{}, usage("comma", path)
		}
		if d.attached(name) || slices.Contains(names, name) {
			return Written{}, fail(CodeItemExists, name)
		}
		links, names = append(links, link), append(names, name)
	}
	return c.inPlace(e.Target, d, paths, []string{command, "add"}, links, func(w *Written) error {
		if len(w.Doc.Info.Attachments) != len(d.Info.Attachments)+len(names) {
			return broken("files of the new PDF")
		}
		dir, err := c.folder()
		if err != nil {
			return err
		}
		if _, err := c.must(e.Source, line([]string{command, "extract"}, nil, append([]string{w.Doc.link, dir}, names...)...)...); err != nil {
			return err
		}
		for i, name := range names {
			want, err := os.ReadFile(links[i])
			got, gotErr := os.ReadFile(filepath.Join(dir, name))
			if err != nil || gotErr != nil || !bytes.Equal(want, got) {
				return broken("content of an embedded file")
			}
		}
		return nil
	})
}

// Detach drops the named files, or every file without a name.
func (c *Client) Detach(e Edit, command string, names []string) (Written, error) {
	d, err := c.attached(e.Source, names)
	if err != nil {
		return Written{}, err
	}
	return c.inPlace(e.Target, d, nil, []string{command, "remove"}, names, func(w *Written) error {
		for _, name := range names {
			if w.Doc.attached(name) {
				return broken("files of the new PDF")
			}
		}
		if len(names) == 0 && len(w.Doc.Info.Attachments) > 0 {
			return broken("files of the new PDF")
		}
		return nil
	})
}

// ExtractFiles writes the named files, or every file without a name.
// pdfcpu exits 0 when it does not find a name, so the client looks first.
func (c *Client) ExtractFiles(t Target, source, command string, names []string) (Parts, error) {
	d, err := c.attached(source, names)
	if err != nil {
		return Parts{}, err
	}
	want := len(names)
	if want == 0 {
		want = len(d.Info.Attachments)
	}
	return c.parts(t, d, func(dir string) []string {
		return line([]string{command, "extract"}, nil, append([]string{d.link, dir}, names...)...)
	}, func(p *Parts, _ string) error {
		if len(p.Names) < want {
			return fail(CodeNothingFound, source) // An embedded file is empty, and no command publishes an empty file.
		}
		return nil
	})
}
