package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Bookmark is one entry of the outline, with its nested entries.
type Bookmark struct {
	Title string     `json:"title"`
	Page  int        `json:"page"`
	Kids  []Bookmark `json:"kids,omitempty"`
}

// CountBookmarks counts the entries of an outline at every depth.
func CountBookmarks(marks []Bookmark) int {
	n := len(marks)
	for _, m := range marks {
		n += CountBookmarks(m.Kids)
	}
	return n
}

func sameBookmarks(a, b []Bookmark) bool {
	return slices.EqualFunc(a, b, func(a, b Bookmark) bool {
		return a.Title == b.Title && a.Page == b.Page && sameBookmarks(a.Kids, b.Kids)
	})
}

type outline struct {
	Bookmarks []Bookmark `json:"bookmarks"`
}

// exported runs an export command and reads its JSON file into value.
func (c *Client) exported(d Doc, command string, value any) (string, error) {
	dir, err := c.folder()
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "out.json")
	if _, err := c.must(d.Path, line([]string{command, "export"}, d.auth, d.link, out)...); err != nil {
		return "", err
	}
	data, err := os.ReadFile(out)
	if err != nil || json.Unmarshal(data, value) != nil {
		return "", broken("exported JSON")
	}
	return out, nil
}

// bookmarks reads the outline from the JSON export, because the text of the list command gives no page numbers.
func (c *Client) bookmarks(d Doc) ([]Bookmark, error) {
	if !d.Info.Bookmarks {
		return []Bookmark{}, nil
	}
	var o outline
	_, err := c.exported(d, "bookmarks", &o)
	return o.Bookmarks, err
}

// Bookmarks lists the outline of a PDF.
func (c *Client) Bookmarks(path string) ([]Bookmark, error) {
	d, err := c.Open(path)
	if err != nil {
		return nil, err
	}
	return c.bookmarks(d)
}

// export writes the JSON file of an export command to its place.
func (c *Client) export(t Target, source, command string, value any) (Written, error) {
	d, err := c.Open(source)
	if err != nil {
		return Written{}, err
	}
	w := Written{Output: t.Path, Before: d, Facts: Facts{}}
	out, overwrite, err := t.check(append([]string{source}, c.inputs...)...)
	if err != nil {
		return w, err
	}
	w.Overwrite = overwrite
	work := func() (string, error) { return c.exported(d, command, value) }
	if t.DryRun {
		_, err = work()
	} else {
		w.Bytes, err = publish(out, t, work)
	}
	return w, err
}

// ExportBookmarks writes the outline as JSON, which ImportBookmarks reads.
func (c *Client) ExportBookmarks(e Edit) (Written, error) {
	var o outline
	w, err := c.export(e.Target, e.Source, "bookmarks", &o)
	if err == nil {
		w.Facts["bookmark_count"] = CountBookmarks(o.Bookmarks)
	}
	return w, err
}

// readJSON reads a JSON file of the user into value.
func readJSON(path string, value any) error {
	if err := checkInput(path); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, value) != nil {
		return fail(CodeInvalidData, path)
	}
	return nil
}

// ImportBookmarks writes an outline from a JSON file. Without replace, it refuses a PDF that has one.
func (c *Client) ImportBookmarks(e Edit, data string, replace bool) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	var o outline
	if err := readJSON(data, &o); err != nil {
		return Written{}, err
	}
	if len(o.Bookmarks) == 0 {
		return Written{}, fail(CodeInvalidData, data)
	}
	link, err := c.stage(data, ".json")
	if err != nil {
		return Written{}, err
	}
	command := []string{"bookmarks", "import"}
	if replace {
		command = append(command, "--replace")
	}
	return c.newPDF(e.Target, []string{e.Source, data}, nil, func(out string) error {
		_, err := c.must(e.Source, line(command, nil, d.link, link, out)...)
		return recode(err, CodeInvalidData, CodeInvalidData, data)
	}, func(w *Written) error {
		w.Before = d
		got, err := c.bookmarks(w.Doc)
		if err != nil {
			return err
		}
		if !sameBookmarks(got, o.Bookmarks) {
			return broken("bookmarks of the new PDF")
		}
		w.Facts["bookmark_count"] = CountBookmarks(got)
		return samePages(w)
	})
}

// RemoveBookmarks drops the whole outline.
func (c *Client) RemoveBookmarks(e Edit) (Written, error) {
	return c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"bookmarks", "remove"}, nil, d.link, out), nil
	}, func(w *Written) error {
		if w.Doc.Info.Bookmarks {
			return broken("bookmarks of the new PDF")
		}
		w.Facts["bookmark_count"] = 0
		return samePages(w)
	})
}

// Keywords lists the keywords of a PDF.
func (c *Client) Keywords(path string) ([]string, error) {
	d, err := c.Open(path)
	return d.Info.Keywords, err
}

// AddKeywords adds words. pdfcpu reads a comma as the end of a keyword, so the client refuses one.
func (c *Client) AddKeywords(e Edit, words []string) (Written, error) {
	for _, word := range words {
		if strings.TrimSpace(word) != word || word == "" || strings.ContainsAny(word, ",;\r\n") {
			return Written{}, usage("keyword", word)
		}
	}
	return c.words(e, "add", words, true)
}

// RemoveKeywords drops the named words, or all of them without a name.
func (c *Client) RemoveKeywords(e Edit, words []string) (Written, error) {
	return c.words(e, "remove", words, false)
}

func (c *Client) words(e Edit, verb string, words []string, present bool) (Written, error) {
	return c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		for _, word := range words {
			if !present && !slices.Contains(d.Info.Keywords, word) {
				return nil, fail(CodeItemNotFound, word)
			}
		}
		return line([]string{"keywords", verb}, nil, append([]string{d.link, out}, words...)...), nil
	}, func(w *Written) error {
		for _, word := range words {
			if slices.Contains(w.Doc.Info.Keywords, word) != present {
				return broken("keywords of the new PDF")
			}
		}
		w.Facts["entries_before"], w.Facts["entries_after"] = len(w.Before.Info.Keywords), len(w.Doc.Info.Keywords)
		return samePages(w)
	})
}

// Properties lists the custom properties of a PDF.
func (c *Client) Properties(path string) (map[string]string, error) {
	d, err := c.Open(path)
	return d.Info.Properties, err
}

// AddProperties sets properties from texts such as Dept=Sales.
func (c *Client) AddProperties(e Edit, pairs []string) (Written, error) {
	want := map[string]string{}
	for _, pair := range pairs {
		name, value, found := strings.Cut(pair, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !found || name == "" || value == "" {
			return Written{}, usage("property", pair)
		}
		want[name] = value
	}
	w, err := c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"properties", "add"}, nil, append([]string{d.link, out}, pairs...)...), nil
	}, func(w *Written) error {
		for name, value := range want {
			if got, _ := w.Doc.Info.property(name); got != value {
				return broken("properties of the new PDF")
			}
		}
		return w.properties()
	})
	return w, recode(err, CodeInvalidData, CodeInvalidData, strings.Join(pairs, " "))
}

func (w *Written) properties() error {
	w.Facts["entries_before"], w.Facts["entries_after"] = len(w.Before.Info.Properties), len(w.Doc.Info.Properties)
	return samePages(w)
}

// RemoveProperties drops the named custom properties, or all of them without a name.
func (c *Client) RemoveProperties(e Edit, names []string) (Written, error) {
	return c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		for _, name := range names {
			if _, found := d.Info.Properties[name]; !found {
				return nil, fail(CodeItemNotFound, name)
			}
		}
		return line([]string{"properties", "remove"}, nil, append([]string{d.link, out}, names...)...), nil
	}, func(w *Written) error {
		for _, name := range names {
			if _, found := w.Doc.Info.Properties[name]; found {
				return broken("properties of the new PDF")
			}
		}
		return w.properties()
	})
}
