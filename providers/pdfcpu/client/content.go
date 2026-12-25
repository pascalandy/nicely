package client

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// contents gives the drawing commands of each page that has some, by page number.
func (c *Client) contents(d Doc) (map[int][]byte, error) {
	dir, err := c.folder()
	if err != nil {
		return nil, err
	}
	if _, err := c.must(d.Path, append(append([]string{"extract", "--mode=content"}, d.auth...), "--", d.link, dir)...); err != nil {
		return nil, err
	}
	names, err := files(dir)
	if err != nil {
		return nil, err
	}
	pages := map[int][]byte{}
	for _, name := range names {
		_, digits, _ := strings.Cut(strings.TrimSuffix(name, ".txt"), "_Content_page_")
		if i := strings.LastIndex(digits, "_"); i >= 0 {
			digits = digits[i+1:]
		}
		page, err := strconv.Atoi(digits)
		data, readErr := os.ReadFile(filepath.Join(dir, name))
		if err != nil || readErr != nil || page < 1 || page > d.Info.Pages {
			return nil, broken("content of the pages")
		}
		pages[page] = data
	}
	return pages, nil
}

// Marks describes the stamps and the watermarks of a PDF. pdfcpu writes both with one mark, and only their place differs.
type Marks struct {
	Pages    int
	Rotation float64
	Behind   bool
}

var mark = regexp.MustCompile(`/Subtype\s*/Watermark[^>]*>>\s*BDC\s+q\s+(-?[\d.]+)\s+(-?[\d.]+)\s`)

// marks reads the marks back from the content. Rotation and Behind describe the mark of the first marked page of s.
func (c *Client) marks(d Doc, s Selection) (Marks, error) {
	pages, err := c.contents(d)
	if err != nil {
		return Marks{}, err
	}
	var m Marks
	for _, data := range pages {
		if mark.Match(data) {
			m.Pages++
		}
	}
	for _, page := range s.Pages {
		all := mark.FindAllSubmatchIndex(pages[page], -1)
		if all == nil {
			continue
		}
		at := all[len(all)-1]
		a, _ := strconv.ParseFloat(string(pages[page][at[2]:at[3]]), 64)
		b, _ := strconv.ParseFloat(string(pages[page][at[4]:at[5]]), 64)
		m.Rotation = math.Round(math.Atan2(b, a)*1800/math.Pi) / 10
		m.Behind = bytes.HasPrefix(bytes.TrimSpace(pages[page]), []byte("/Artifact"))
		break
	}
	return m, nil
}

// Mark describes a stamp or a watermark. Exactly one of Text, Image, and PDF is set. PDF gives its first page.
type Mark struct {
	Edit
	Text, Image, PDF string
	Update           bool
}

// AddMark puts a stamp over the content, or a watermark behind it. Update first removes each stamp and watermark.
func (c *Client) AddMark(m Mark, command string) (Written, error) {
	mode, value := "--mode=text", m.Text
	switch {
	case m.Image != "":
		if !isImage(m.Image) {
			return Written{}, usage("image", m.Image)
		}
		link, err := c.stage(m.Image, "")
		if err != nil {
			return Written{}, err
		}
		if _, err := c.importable(m.Image, link); err != nil {
			return Written{}, err
		}
		mode, value = "--mode=image", link
	case m.PDF != "":
		d, err := c.Open(m.PDF)
		if err != nil {
			return Written{}, err
		}
		mode, value = "--mode=pdf", d.link+":1"
	case strings.TrimSpace(m.Text) == "":
		return Written{}, usage("text", m.Text)
	}
	verb := "add"
	before := Marks{}
	if m.Update {
		verb = "update"
		var err error
		if _, before, err = c.marked(m.Source); err != nil {
			return Written{}, err
		}
	}
	return c.selected(m.Edit, func(s Selection, in, out string) []string {
		return line([]string{command, verb, mode}, s.flags(), value, m.Layout, in, out)
	}, func(w *Written, s Selection) error {
		if err := samePages(w); err != nil {
			return err
		}
		after, err := c.marks(w.Doc, s)
		if err != nil {
			return err
		}
		if after.Pages < s.Count() {
			return broken("marks of the new PDF")
		}
		images, err := c.images(w.Doc)
		if err != nil {
			return err
		}
		w.Facts["marked_pages"], w.Facts["rotation"], w.Facts["behind_content"] = after.Pages, after.Rotation, after.Behind
		w.Facts["image_count"] = CountImages(images)
		if m.Update {
			w.Facts["marked_before"] = before.Pages
		}
		return nil
	})
}

// marked opens a PDF that has at least one mark. pdfcpu adds a stamp and exits 0 when an update finds none.
func (c *Client) marked(path string) (Doc, Marks, error) {
	d, err := c.Open(path)
	if err != nil {
		return d, Marks{}, err
	}
	all, err := selectPages("", d.Info.Pages)
	if err != nil {
		return d, Marks{}, err
	}
	m, err := c.marks(d, all)
	if err == nil && m.Pages == 0 {
		err = fail(CodeNothingFound, path)
	}
	return d, m, err
}

// RemoveMarks drops every stamp and watermark.
func (c *Client) RemoveMarks(e Edit, command string) (Written, error) {
	d, before, err := c.marked(e.Source)
	if err != nil {
		return Written{}, err
	}
	return c.editDoc(e.Target, d, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{command, "remove"}, nil, d.link, out), nil
	}, func(w *Written) error {
		all, _ := selectPages("", w.Doc.Info.Pages)
		after, err := c.marks(w.Doc, all)
		if err != nil {
			return err
		}
		if after.Pages >= before.Pages {
			return broken("marks of the new PDF")
		}
		w.Facts["marked_before"], w.Facts["marked_pages"] = before.Pages, after.Pages
		return samePages(w)
	})
}
