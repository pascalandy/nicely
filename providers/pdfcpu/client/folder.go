package client

import (
	"fmt"
	"path/filepath"
	"slices"
)

// Parts says what a command wrote into a folder. Pages is the number of pages of all new PDFs.
type Parts struct {
	Folder string
	Names  []string
	Bytes  int64
	Pages  int
	Facts  Facts
}

// parts runs a command that fills a folder. It works in a private folder, then publishes only new names.
func (c *Client) parts(t Target, d Doc, args func(dir string) []string, verify func(p *Parts, dir string) error) (Parts, error) {
	p := Parts{Folder: t.Path, Facts: Facts{}}
	if err := checkFolder(t.Path); err != nil {
		return p, err
	}
	dir, err := c.folder()
	if err != nil {
		return p, err
	}
	if _, err := c.must(d.Path, args(dir)...); err != nil {
		return p, err
	}
	if p.Names, err = files(dir); err != nil {
		return p, err
	}
	if len(p.Names) == 0 {
		return p, fail(CodeNothingFound, d.Path)
	}
	if err := verify(&p, dir); err != nil {
		return p, err
	}
	p.Bytes, err = fill(t.Path, dir, p.Names, t.DryRun)
	return p, err
}

// countPages reads each new PDF back.
func (c *Client) countPages(p *Parts, dir string) error {
	links := make([]string, 0, len(p.Names))
	for _, name := range p.Names {
		link := filepath.Join(dir, name)
		if err := checkEnd(link); err != nil {
			return err
		}
		links = append(links, link)
	}
	for some := range slices.Chunk(links, 100) {
		infos, err := c.info(p.Folder, nil, some...)
		if err != nil {
			return outcomeOr(err, broken("structure of a new PDF"))
		}
		for _, info := range infos {
			p.Pages += info.Pages
		}
	}
	return nil
}

// SplitRequest cuts a PDF after each Span pages, before each page of Before, or at its top bookmarks.
type SplitRequest struct {
	Target
	Source    string
	Span      int
	Before    []int
	Bookmarks bool
}

// Split writes one PDF per part.
func (c *Client) Split(req SplitRequest) (Parts, error) {
	d, err := c.Open(req.Source)
	if err != nil {
		return Parts{}, err
	}
	want, total := 0, d.Info.Pages
	flags, operands := []string{"--mode=span"}, []string{fmt.Sprint(req.Span)}
	switch {
	case req.Bookmarks:
		marks, err := c.bookmarks(d)
		if err != nil {
			return Parts{}, err
		}
		if len(marks) == 0 {
			return Parts{}, fail(CodeNothingFound, req.Source)
		}
		want, flags, operands = len(marks), []string{"--mode=bookmark"}, nil
	case len(req.Before) > 0:
		operands = nil
		for i, page := range req.Before {
			if page > total {
				return Parts{}, fail(CodePageNotFound, fmt.Sprint(page))
			}
			if page < 2 || i > 0 && page <= req.Before[i-1] {
				return Parts{}, usage("before", fmt.Sprint(page))
			}
			operands = append(operands, fmt.Sprint(page))
		}
		want, flags = len(req.Before)+1, []string{"--mode=page"}
	case req.Span < 1:
		return Parts{}, usage("span", fmt.Sprint(req.Span))
	default:
		want = (total + req.Span - 1) / req.Span
	}
	return c.parts(req.Target, d, func(dir string) []string {
		return line([]string{"split"}, flags, append([]string{d.link, dir}, operands...)...)
	}, func(p *Parts, dir string) error {
		// Two bookmarks with one title give one name, and pdfcpu replaces the first part without a word.
		if req.Bookmarks && len(p.Names) < want {
			return fail(CodeItemExists, req.Source)
		}
		if err := c.countPages(p, dir); err != nil {
			return err
		}
		if len(p.Names) != want || !req.Bookmarks && p.Pages != total {
			return broken("parts of the split")
		}
		p.Facts["source_pages"] = total
		return nil
	})
}

// Tiles cuts each selected page in parts: cut, ndown, or poster. Each page gives one PDF.
func (c *Client) Tiles(e Edit, command string, number int) (Parts, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Parts{}, err
	}
	s, err := selectPages(e.Pages, d.Info.Pages)
	if err != nil {
		return Parts{}, err
	}
	operands := []string{e.Layout}
	if command == "ndown" {
		if !slices.Contains([]int{2, 3, 4, 8, 9, 12, 16}, number) {
			return Parts{}, usage("nup", fmt.Sprint(number))
		}
		operands = []string{fmt.Sprint(number)}
	}
	return c.parts(e.Target, d, func(dir string) []string {
		return line([]string{command}, s.flags(), append(operands, d.link, dir)...)
	}, func(p *Parts, dir string) error {
		p.Facts["pages_selected"] = s.Count()
		if len(p.Names) != s.Count() {
			return broken("parts of the pages")
		}
		return c.countPages(p, dir)
	})
}

// Extract writes the images, fonts, drawing commands, pages, or metadata of a PDF as files.
func (c *Client) Extract(e Edit, mode string) (Parts, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Parts{}, err
	}
	s, err := selectPages(e.Pages, d.Info.Pages)
	if err != nil {
		return Parts{}, err
	}
	if mode == "meta" && e.Pages != "" {
		return Parts{}, usage("meta_pages", e.Pages)
	}
	return c.parts(e.Target, d, func(dir string) []string {
		return line([]string{"extract", "--mode=" + mode}, s.flags(), d.link, dir)
	}, func(p *Parts, dir string) error {
		p.Facts["pages_selected"] = s.Count()
		if mode != "page" {
			return nil
		}
		if len(p.Names) != s.Count() {
			return broken("number of extracted pages")
		}
		return c.countPages(p, dir)
	})
}
