package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// source is one page of an input, with the rotation that it gets.
type source struct{ input, page, rotation int }

var (
	rangeShape = regexp.MustCompile(`^([A-Z]*)(?:(r?(?:[0-9]+|end))(?:-(r?(?:[0-9]+|end)))?)?(even|odd)?((?:~r?(?:[0-9]+|end)(?:-r?(?:[0-9]+|end))?)*)(north|east|south|west|left|right|down)?$`)
	turns      = map[string]int{"north": 0, "east": 90, "south": 180, "west": 270}
	relative   = map[string]int{"left": 270, "right": 90, "down": 180}
)

// pageNumber reads 3, r3, end, or rend. It returns 0 for a page that the document does not have.
func pageNumber(text string, pages int) int {
	digits, reverse := strings.CutPrefix(text, "r")
	n := pages
	if digits != "end" {
		var err error
		if n, err = strconv.Atoi(digits); err != nil {
			return 0
		}
	}
	if reverse {
		n = pages + 1 - n
	}
	if n < 1 || n > pages {
		return 0
	}
	return n
}

// expand gives the pages of one range in order, as the operation cat of sources/pdftk-help.txt defines it.
// pdftk takes page 0 for every page, and stops with a Java exception on a range without pages, so both are refused here.
func expand(text string, docs []Report) ([]source, error) {
	m := rangeShape.FindStringSubmatch(text)
	// pdftk refuses a rotation alone.
	if m == nil || m[1]+m[2]+m[4]+m[5] == "" {
		return nil, usage("range", text)
	}
	input := 0
	if m[1] != "" {
		for input < len(docs) && handle(input) != m[1] {
			input++
		}
		if input == len(docs) {
			return nil, usage("handle", text)
		}
	}
	doc := docs[input].Pages
	first, last := 1, len(doc)
	if m[2] != "" {
		first = pageNumber(m[2], len(doc))
		last = first
	}
	if m[3] != "" {
		last = pageNumber(m[3], len(doc))
	}
	if first == 0 || last == 0 {
		return nil, usage("page", text)
	}
	dropped := map[int]bool{}
	for cut := range strings.SplitSeq(strings.TrimPrefix(m[5], "~"), "~") {
		if cut == "" {
			continue
		}
		from, to, isRange := strings.Cut(cut, "-")
		a := pageNumber(from, len(doc))
		b := a
		if isRange {
			b = pageNumber(to, len(doc))
		}
		if a == 0 || b == 0 {
			return nil, usage("page", text)
		}
		// pdftk leaves out other pages than asked when the bounds after ~ go down.
		if b < a {
			return nil, usage("range", text)
		}
		for n := a; n <= b; n++ {
			dropped[n] = true
		}
	}
	var out []source
	for n := min(first, last); n <= max(first, last); n++ {
		if dropped[n] || m[4] == "even" && n%2 != 0 || m[4] == "odd" && n%2 == 0 {
			continue
		}
		turn := doc[n-1].Rotation
		if to, ok := turns[m[6]]; ok {
			turn = to
		} else {
			turn = (turn + relative[m[6]]) % 360
		}
		out = append(out, source{input, n, turn})
	}
	if last < first {
		slices.Reverse(out)
	}
	if len(out) == 0 {
		return nil, usage("empty", text)
	}
	return out, nil
}

// plan gives the pages of a cat or a shuffle. Without ranges, every input comes whole.
func plan(ranges []string, docs []Report, shuffled bool) ([]source, error) {
	if len(ranges) == 0 {
		for i := range docs {
			ranges = append(ranges, handle(i))
		}
	}
	var parts [][]source
	longest := 0
	for _, text := range ranges {
		part, err := expand(text, docs)
		if err != nil {
			return nil, err
		}
		parts, longest = append(parts, part), max(longest, len(part))
	}
	if !shuffled {
		return slices.Concat(parts...), nil
	}
	var out []source
	for i := range longest {
		for _, part := range parts {
			if i < len(part) {
				out = append(out, part[i])
			}
		}
	}
	return out, nil
}

// pages gives the page list that a plan must produce.
func pagesOf(list []source, docs []Report) []Page {
	out := make([]Page, len(list))
	for i, s := range list {
		out[i] = docs[s.input].Pages[s.page-1]
		out[i].Number, out[i].Rotation = i+1, s.rotation
	}
	return out
}

// rotate gives the page list after the rotations, which add up when two ranges name one page.
func rotate(ranges []string, doc Report) ([]Page, error) {
	doc.Pages = slices.Clone(doc.Pages)
	for _, text := range ranges {
		m := rangeShape.FindStringSubmatch(text)
		if m == nil || m[1] != "" || m[6] == "" {
			return nil, usage("rotation", text)
		}
		list, err := expand(text, []Report{doc})
		if err != nil {
			return nil, err
		}
		for _, s := range list {
			doc.Pages[s.page-1].Rotation = s.rotation
		}
	}
	return doc.Pages, nil
}
