package client

import (
	"encoding/json"
	"slices"
	"strconv"
)

// Annotation is one annotation. Object is its number inside the PDF.
type Annotation struct {
	Page   int       `json:"page"`
	Type   string    `json:"type"`
	Object int       `json:"object"`
	ID     string    `json:"id,omitempty"`
	Rect   []float64 `json:"rect"`
}

func (c *Client) annotations(d Doc) ([]Annotation, error) {
	r, err := c.must(d.Path, line([]string{"annotations", "list", "--json"}, nil, d.link)...)
	if err != nil {
		return nil, err
	}
	if string(r.stdout) == "0 annotations available\n" {
		return []Annotation{}, nil
	}
	var answer struct {
		Annotations map[string][]struct {
			Type   string    `json:"type"`
			Object int       `json:"objNr"`
			ID     string    `json:"id"`
			Rect   []float64 `json:"rect"`
		} `json:"annotations"`
	}
	if err := json.Unmarshal(r.stdout, &answer); err != nil {
		return nil, broken("pdfcpu annotations list")
	}
	all := []Annotation{}
	for key, some := range answer.Annotations {
		page, err := strconv.Atoi(key)
		if err != nil || page < 1 || page > d.Info.Pages {
			return nil, broken("pdfcpu annotations list")
		}
		for _, a := range some {
			all = append(all, Annotation{page, a.Type, a.Object, a.ID, a.Rect})
		}
	}
	slices.SortFunc(all, func(a, b Annotation) int {
		if a.Page != b.Page {
			return a.Page - b.Page
		}
		return a.Object - b.Object
	})
	return all, nil
}

// Annotations lists the annotations of a PDF, page by page.
func (c *Client) Annotations(path string) ([]Annotation, error) {
	d, err := c.Open(path)
	if err != nil {
		return nil, err
	}
	return c.annotations(d)
}

// RemoveAnnotations drops the annotations of the selected pages.
// Each filter is a type, an object number, or an ID. Without a filter, every annotation goes.
func (c *Client) RemoveAnnotations(e Edit, filters []string) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	before, err := c.annotations(d)
	if err != nil {
		return Written{}, err
	}
	s, err := selectPages(e.Pages, d.Info.Pages)
	if err != nil {
		return Written{}, err
	}
	matches := func(a Annotation, filter string) bool {
		return slices.Contains(s.Pages, a.Page) && (a.Type == filter || strconv.Itoa(a.Object) == filter || a.ID != "" && a.ID == filter)
	}
	for _, filter := range filters {
		if !slices.ContainsFunc(before, func(a Annotation) bool { return matches(a, filter) }) {
			return Written{}, fail(CodeItemNotFound, filter)
		}
	}
	if !slices.ContainsFunc(before, func(a Annotation) bool { return slices.Contains(s.Pages, a.Page) }) {
		return Written{}, fail(CodeNothingFound, e.Source)
	}
	return c.editDoc(e.Target, d, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"annotations", "remove"}, s.flags(), append([]string{d.link, out}, filters...)...), nil
	}, func(w *Written) error {
		after, err := c.annotations(w.Doc)
		if err != nil {
			return err
		}
		if len(after) >= len(before) {
			return broken("annotations of the new PDF")
		}
		w.Facts["entries_before"], w.Facts["entries_after"] = len(before), len(after)
		return samePages(w)
	})
}
