package client

import (
	"bytes"
	"os"
	"strings"
)

// Merge joins PDFs. Zip takes one page of each of two PDFs in turn. Divider adds a blank page between two PDFs.
func (c *Client) Merge(t Target, sources []string, zip, divider bool) (Written, error) {
	if len(sources) < 2 || zip && len(sources) != 2 {
		return Written{}, usage("merge", strings.Join(sources, " "))
	}
	pages := 0
	links := make([]string, 0, len(sources))
	var first, last Doc
	for i, source := range sources {
		d, err := c.Open(source)
		if err != nil {
			return Written{}, err
		}
		last = d
		if i == 0 {
			first = d
		}
		first.Info.Signatures = first.Info.Signatures || d.Info.Signatures
		first.Repaired = first.Repaired || d.Repaired
		pages += d.Info.Pages
		links = append(links, d.link)
	}
	flags := []string{"--mode=create"}
	if zip {
		flags = []string{"--mode=zip"}
	}
	if divider {
		flags = append(flags, "--divider")
		pages += len(sources) - 1
	}
	return c.newPDF(t, sources, nil, func(out string) error {
		_, err := c.must(sources[0], line([]string{"merge"}, flags, append([]string{out}, links...)...)...)
		return err
	}, func(w *Written) error {
		w.Before = first
		w.Facts["input_count"] = len(sources)
		if err := w.want(pages); err != nil {
			return err
		}
		other, err := c.contents(last)
		if err != nil {
			return err
		}
		after, err := c.contents(w.Doc)
		if err != nil {
			return err
		}
		// The last PDF gives page 2 of a zip, and ends any other merge.
		at := pages - last.Info.Pages + 1
		if zip {
			at = 2
		}
		w.Facts["last_input_page"], w.Facts["content_matches"] = at, bytes.Equal(other[1], after[at])
		return nil
	})
}

// Create draws a PDF from a JSON description.
// pdfcpu exits 0 without an image that it cannot open, so the client looks for each image first.
func (c *Client) Create(t Target, data string) (Written, error) {
	var page any
	if err := readJSON(data, &page); err != nil {
		return Written{}, err
	}
	images := map[string]bool{}
	names := map[string]string{}
	sources(page, images, names)
	for image := range images {
		path := resolve(image, names)
		scheme := strings.ToLower(path)
		if strings.HasPrefix(scheme, "http:") || strings.HasPrefix(scheme, "https:") {
			return Written{}, fail(CodeNetwork, path)
		}
		link, err := c.stage(path, "")
		if err != nil {
			return Written{}, err
		}
		if isImage(path) {
			if _, err := c.importable(path, link); err != nil {
				return Written{}, err
			}
		}
	}
	link, err := c.stage(data, ".json")
	if err != nil {
		return Written{}, err
	}
	return c.newPDF(t, []string{data}, nil, func(out string) error {
		r, err := c.must(data, line([]string{"create"}, nil, link, out)...)
		if err == nil && strings.Contains(r.stderr, "pdfcpu is offline, can't get ") {
			err = fail(CodeNetwork, data)
		}
		if _, statErr := os.Stat(out); err == nil && statErr != nil {
			err = broken("new PDF")
		}
		return err
	}, func(w *Written) error {
		found, err := c.images(w.Doc)
		if err != nil {
			return err
		}
		w.Facts["image_count"] = CountImages(found)
		return nil
	})
}

// sources collects each image source, and the paths behind the names of the keys files and dirs.
func sources(value any, images map[string]bool, names map[string]string) {
	switch v := value.(type) {
	case []any:
		for _, one := range v {
			sources(one, images, names)
		}
	case map[string]any:
		for key, one := range v {
			text, isText := one.(string)
			table, isTable := one.(map[string]any)
			switch {
			case strings.EqualFold(key, "src") && isText:
				images[text] = true
			case isTable && (strings.EqualFold(key, "files") || strings.EqualFold(key, "dirs")):
				for name, path := range table {
					if s, ok := path.(string); ok {
						names[strings.ToLower(key)+"/"+name] = s
					}
				}
			default:
				sources(one, images, names)
			}
		}
	}
}

// resolve follows one name such as $logo or $dir/logo.png, as pdfcpu does.
func resolve(path string, names map[string]string) string {
	if name, ok := strings.CutPrefix(path, "$"); ok {
		if file, found := names["files/"+name]; found {
			path = file
		}
	}
	if rest, ok := strings.CutPrefix(path, "$"); ok {
		if dir, file, cut := strings.Cut(rest, "/"); cut {
			if folder := names["dirs/"+dir]; folder != "" {
				return folder + "/" + file
			}
			return file
		}
	}
	return path
}
