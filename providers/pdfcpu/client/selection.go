package client

import (
	"slices"
	"strconv"
	"strings"
)

// Selection is a page selection that the client read. Pages holds the page numbers in the order of the text.
type Selection struct {
	text  string
	Pages []int
}

// flags gives the selection to pdfcpu, and nothing for every page.
func (s Selection) flags() []string {
	if s.text == "" {
		return nil
	}
	return []string{"--pages=" + s.text}
}

// Count is the number of distinct pages.
func (s Selection) Count() int {
	pages := slices.Clone(s.Pages)
	slices.Sort(pages)
	return len(slices.Compact(pages))
}

// selectPages reads a list such as 1,3-5,8-,odd. An empty text selects every page.
// pdfcpu exits 0 and does nothing for a page after the last one, so the client refuses it here.
func selectPages(text string, total int) (Selection, error) {
	s := Selection{text: text}
	add := func(from, to, step int) {
		for page := from; page <= to; page += step {
			s.Pages = append(s.Pages, page)
		}
	}
	if text == "" {
		add(1, total, 1)
		return s, nil
	}
	for _, part := range strings.Split(text, ",") {
		switch part {
		case "even":
			add(2, total, 2)
			continue
		case "odd":
			add(1, total, 2)
			continue
		}
		first, last, ranged := strings.Cut(part, "-")
		from, to := 1, total
		var err error
		if first != "" {
			if from, err = pageNumber(first, text, total); err != nil {
				return s, err
			}
		}
		if last != "" {
			if to, err = pageNumber(last, text, total); err != nil {
				return s, err
			}
		}
		if !ranged {
			to = from
		}
		if first == "" && last == "" || from > to {
			return s, usage("pages", text)
		}
		add(from, to, 1)
	}
	if len(s.Pages) == 0 {
		return s, fail(CodePageNotFound, text)
	}
	return s, nil
}

func pageNumber(digits, text string, total int) (int, error) {
	n, err := strconv.Atoi(digits)
	if err != nil || n < 1 || strings.ContainsAny(digits, "+-") {
		return 0, usage("pages", text)
	}
	if n > total {
		return 0, fail(CodePageNotFound, text)
	}
	return n, nil
}
