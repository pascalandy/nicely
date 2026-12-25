package client

import (
	"bytes"
	"fmt"
	"math"
	"slices"
)

// Edit describes a change of one PDF into a new PDF. Layout is a description that pdfcpu reads, such as scale:2.
type Edit struct {
	Target
	Source, Pages, Layout string
}

// call gives the arguments of pdfcpu for a source and a new file.
type call func(d Doc, out string) ([]string, error)

// edit opens the source, runs one command on it, and reads the new PDF back.
func (c *Client) edit(t Target, source string, auth []string, args call, verify func(w *Written) error) (Written, error) {
	d, err := c.Open(source, auth...)
	if err != nil {
		return Written{}, err
	}
	return c.editDoc(t, d, auth, args, verify)
}

func (c *Client) editDoc(t Target, d Doc, after []string, args call, verify func(w *Written) error) (Written, error) {
	return c.newPDF(t, []string{d.Path}, after, func(out string) error {
		list, err := args(d, out)
		if err != nil {
			return err
		}
		_, err = c.must(d.Path, list...)
		return err
	}, func(w *Written) error {
		w.Before = d
		return verify(w)
	})
}

// want refuses a new PDF with another number of pages than the job promises.
func (w *Written) want(pages int) error {
	if w.Doc.Info.Pages != pages {
		return broken("pages of the new PDF")
	}
	return nil
}

// samePages accepts a result that keeps every page.
func samePages(w *Written) error { return w.want(w.Before.Info.Pages) }

// selected runs a command with a page selection, and passes the selection to verify.
func (c *Client) selected(e Edit, args func(s Selection, in, out string) []string, verify func(w *Written, s Selection) error) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	s, err := selectPages(e.Pages, d.Info.Pages)
	if err != nil {
		return Written{}, err
	}
	return c.editDoc(e.Target, d, nil, func(d Doc, out string) ([]string, error) {
		return args(s, d.link, out), nil
	}, func(w *Written) error {
		w.Facts["pages_selected"] = s.Count()
		return verify(w, s)
	})
}

// line joins a command, its flags, and its operands, which start after "--".
func line(command []string, flags []string, operands ...string) []string {
	list := append(append([]string{}, command...), flags...)
	return append(append(list, "--"), operands...)
}

// Optimize drops redundant resources.
func (c *Client) Optimize(e Edit) (Written, error) {
	return c.edit(e.Target, e.Source, nil, func(d Doc, out string) ([]string, error) {
		return line([]string{"optimize"}, nil, d.link, out), nil
	}, func(w *Written) error {
		before, err := storedImages(w.Before)
		if err != nil {
			return err
		}
		after, err := storedImages(w.Doc)
		if err != nil {
			return err
		}
		w.Facts["images_before"], w.Facts["images_after"] = before, after
		return samePages(w)
	})
}

// Trim keeps the selected pages in the order of the source.
func (c *Client) Trim(e Edit) (Written, error) {
	return c.selected(e, func(s Selection, in, out string) []string {
		return line([]string{"trim"}, s.flags(), in, out)
	}, func(w *Written, s Selection) error {
		pages := slices.Clone(s.Pages)
		slices.Sort(pages)
		return c.sequence(w, slices.Compact(pages))
	})
}

// Collect puts the selected pages in the order of the selection, also twice.
func (c *Client) Collect(e Edit) (Written, error) {
	return c.selected(e, func(s Selection, in, out string) []string {
		return line([]string{"collect"}, s.flags(), in, out)
	}, func(w *Written, s Selection) error { return c.sequence(w, s.Pages) })
}

// sequence checks the number of pages, and compares the content of each new page with its page of the source.
func (c *Client) sequence(w *Written, pages []int) error {
	if err := w.want(len(pages)); err != nil {
		return err
	}
	before, err := c.contents(w.Before)
	if err != nil {
		return err
	}
	after, err := c.contents(w.Doc)
	if err != nil {
		return err
	}
	match := true
	for i, page := range pages {
		match = match && bytes.Equal(before[page], after[i+1])
	}
	w.Facts["content_matches"] = match
	return nil
}

// InsertPages adds one blank page before or after each selected page.
func (c *Client) InsertPages(e Edit, after bool) (Written, error) {
	mode := "--mode=before"
	if after {
		mode = "--mode=after"
	}
	return c.selected(e, func(s Selection, in, out string) []string {
		operands := []string{in, out}
		if e.Layout != "" {
			operands = []string{e.Layout, in, out}
		}
		return line([]string{"pages", "insert", mode}, s.flags(), operands...)
	}, func(w *Written, s Selection) error {
		pages, err := c.pages(w.Doc)
		if err != nil {
			return err
		}
		// The first new page is before or after the first selected one.
		first := s.Pages[0]
		for _, page := range s.Pages {
			first = min(first, page)
		}
		if after {
			first++
		}
		if err := w.want(w.Before.Info.Pages + s.Count()); err != nil {
			return err
		}
		size := pages[first-1].box("media").size()
		w.Facts["first_blank_page"], w.Facts["blank_width"], w.Facts["blank_height"] = first, size.Width, size.Height
		return nil
	})
}

// RemovePages drops the selected pages. It refuses to drop them all.
func (c *Client) RemovePages(e Edit) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	if s, err := selectPages(e.Pages, d.Info.Pages); err == nil && s.Count() == d.Info.Pages {
		return Written{}, usage("all_pages", e.Pages)
	}
	return c.selected(e, func(s Selection, in, out string) []string {
		return line([]string{"pages", "remove"}, s.flags(), in, out)
	}, func(w *Written, s Selection) error {
		var kept []int
		for page := range w.Before.Info.Pages {
			if !slices.Contains(s.Pages, page+1) {
				kept = append(kept, page+1)
			}
		}
		return c.sequence(w, kept)
	})
}

// geometry runs a command that changes the shape of the selected pages, and reports the first one.
func (c *Client) geometry(e Edit, args func(s Selection, in, out string) []string, box string, check func(before, after Page) error) (Written, error) {
	return c.selected(e, args, func(w *Written, s Selection) error {
		if err := samePages(w); err != nil {
			return err
		}
		before, err := c.pages(w.Before)
		if err != nil {
			return err
		}
		after, err := c.pages(w.Doc)
		if err != nil {
			return err
		}
		for _, page := range s.Pages {
			if err := check(before[page-1], after[page-1]); err != nil {
				return err
			}
		}
		first := after[s.Pages[0]-1]
		size := first.box(box).size()
		w.Facts["pages_changed"] = changed(before, after)
		w.Facts["selected_width"], w.Facts["selected_height"], w.Facts["selected_rotation"] = size.Width, size.Height, first.Rotation
		return nil
	})
}

func anyShape(_, _ Page) error { return nil }

// Rotate turns the selected pages clockwise.
func (c *Client) Rotate(e Edit, degrees int) (Written, error) {
	if degrees%90 != 0 || degrees%360 == 0 {
		return Written{}, usage("degrees", fmt.Sprint(degrees))
	}
	return c.geometry(e, func(s Selection, in, out string) []string {
		return line([]string{"rotate"}, s.flags(), in, fmt.Sprint(degrees%360), out)
	}, "media", func(before, after Page) error {
		if ((before.Rotation+degrees)%360+360)%360 != after.Rotation {
			return broken("rotation of the new PDF")
		}
		return nil
	})
}

// Resize changes the paper size of the selected pages and scales their content.
func (c *Client) Resize(e Edit) (Written, error) { return c.shape(e, "media", "resize") }

// Crop sets the visible part of the selected pages.
func (c *Client) Crop(e Edit) (Written, error) { return c.shape(e, "crop", "crop") }

// AddBoxes sets page boundaries.
func (c *Client) AddBoxes(e Edit) (Written, error) { return c.shape(e, "trim", "boxes", "add") }

// RemoveBoxes drops page boundaries, such as trim,bleed.
func (c *Client) RemoveBoxes(e Edit) (Written, error) { return c.shape(e, "trim", "boxes", "remove") }

func (c *Client) shape(e Edit, box string, command ...string) (Written, error) {
	return c.geometry(e, func(s Selection, in, out string) []string {
		return line(command, s.flags(), e.Layout, in, out)
	}, box, anyShape)
}

// Zoom scales the content of the selected pages and keeps the paper size.
func (c *Client) Zoom(e Edit) (Written, error) {
	return c.selected(e, func(s Selection, in, out string) []string {
		return line([]string{"zoom"}, s.flags(), e.Layout, in, out)
	}, func(w *Written, _ Selection) error {
		if err := samePages(w); err != nil {
			return err
		}
		before, err := c.contents(w.Before)
		if err != nil {
			return err
		}
		after, err := c.contents(w.Doc)
		if err != nil {
			return err
		}
		n := 0
		for page := range w.Doc.Info.Pages {
			if string(before[page+1]) != string(after[page+1]) {
				n++
			}
		}
		w.Facts["pages_changed"] = n
		return nil
	})
}

// Sheets puts several pages on each sheet: nup and booklet take one number, and grid takes rows and columns.
func (c *Client) Sheets(e Edit, command string, numbers ...int) (Written, error) {
	perSheet := 1
	for _, n := range numbers {
		if n < 1 || n > 100 {
			return Written{}, usage(command, fmt.Sprint(n))
		}
		perSheet *= n
	}
	valid := map[string]map[int]bool{"nup": {2: true, 3: true, 4: true, 8: true, 9: true, 12: true, 16: true}, "booklet": {2: true, 4: true, 6: true, 8: true}}[command]
	if valid != nil && !valid[perSheet] {
		return Written{}, usage(command, fmt.Sprint(perSheet))
	}
	return c.selected(e, func(s Selection, in, out string) []string {
		var operands []string
		if e.Layout != "" {
			operands = append(operands, e.Layout)
		}
		operands = append(operands, out)
		for _, n := range numbers {
			operands = append(operands, fmt.Sprint(n))
		}
		return line([]string{command}, s.flags(), append(operands, in)...)
	}, func(w *Written, s Selection) error {
		if command == "booklet" {
			return nil // A booklet adds blank pages, so the number of sheets depends on its type.
		}
		return w.want(int(math.Ceil(float64(s.Count()) / float64(perSheet))))
	})
}
