package client

import (
	"strconv"
	"strings"
)

// Options holds the flags as the caller wrote them. An empty value keeps the default of pdftotext.
type Options struct {
	First, Last, Crop, Encoding, Hyphens, Spacing string
	NoDiagonal, NoPageBreaks, URLs                bool
}

const (
	pageLimit    = 9_999_999
	cropLimit    = 100_000
	spacingLimit = 10
)

// verbArgs selects the job.
var verbArgs = map[string][]string{
	"text":   nil,
	"layout": {"-layout"},
	"raw":    {"-raw"},
	"html":   {"-htmlmeta"},
	"words":  {"-bbox"},
	"blocks": {"-bbox-layout"},
	"table":  {"-tsv"},
}

func whole(value string, low, high int) (int, bool) {
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= low && n <= high && strconv.Itoa(n) == value
}

// args gives the call that every output comes from: UTF-8 with page breaks.
func (r Request) args() ([]string, error) {
	args := append([]string{}, verbArgs[r.Verb]...)
	pages := [2]int{1, pageLimit}
	for i, page := range []struct{ flag, value string }{{"-f", r.First}, {"-l", r.Last}} {
		if page.value == "" {
			continue
		}
		n, ok := whole(page.value, 1, pageLimit)
		if !ok {
			return nil, invalid("pages", "a page number must be a whole number from 1 to %d", pageLimit)
		}
		pages[i] = n
		args = append(args, page.flag, page.value)
	}
	if pages[0] > pages[1] {
		return nil, invalid("pages", "the first page is after the last page")
	}
	if r.Crop != "" {
		parts := strings.Split(r.Crop, ",")
		if len(parts) != 4 {
			return nil, invalid("crop", "--crop needs four numbers")
		}
		for i, flag := range []string{"-x", "-y", "-W", "-H"} {
			// A width or a height of 0 would mean the whole page.
			if _, ok := whole(parts[i], i/2, cropLimit); !ok {
				return nil, invalid("crop", "--crop holds a number out of range")
			}
			args = append(args, flag, parts[i])
		}
	}
	if r.Hyphens != "" {
		args = append(args, "-remove-hyphens", r.Hyphens)
	}
	if r.Spacing != "" {
		n, err := strconv.ParseFloat(r.Spacing, 64)
		if err != nil || !(n > 0 && n <= spacingLimit) || strings.Trim(r.Spacing, "0123456789.") != "" {
			return nil, invalid("spacing", "--column-spacing must be above 0 and at most %d", spacingLimit)
		}
		args = append(args, "-colspacing", r.Spacing)
	}
	if r.NoDiagonal {
		args = append(args, "-nodiag")
	}
	if r.URLs {
		args = append(args, "-urls")
	}
	return args, nil
}
