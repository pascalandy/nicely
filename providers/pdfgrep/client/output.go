package client

import (
	"bytes"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Line is one line, or one matched text, of a page. Its text can hold a line break when the match crosses one.
type Line struct {
	File  string `json:"file"`
	Page  int    `json:"page,omitempty"`
	Label string `json:"label,omitempty"`
	Text  string `json:"text"`
	// Context marks a line that only surrounds a match.
	Context bool `json:"context,omitempty"`
}

// FileCount is the number of matches in one file.
type FileCount struct {
	File  string `json:"file"`
	Count int    `json:"count"`
}

// PageCount is the number of matches on one page.
type PageCount struct {
	File  string `json:"file"`
	Page  int    `json:"page,omitempty"`
	Label string `json:"label,omitempty"`
	Count int    `json:"count"`
}

// Problem is a part of the search that pdfgrep could not read.
// Kind is unreadable, unreadable_page, or no_text.
type Problem struct {
	File string `json:"file"`
	Page int    `json:"page,omitempty"`
	Kind string `json:"problem"`
}

// Result holds the list of its verb, and every problem.
type Result struct {
	Lines    []Line
	Counts   []FileCount
	Pages    []PageCount
	Files    []string
	Found    bool
	Problems []Problem
}

// original gives the path as the caller wrote it, for a file that the caller named. It gives "" for another file.
func (r Request) original(file string) string {
	for _, path := range r.Paths {
		if file == path || file == "./"+path && strings.HasPrefix(path, "-") {
			return path
		}
	}
	return ""
}

// known gives the path to report for a file, and whether the call can have read it.
func (r Request) known(file string) (string, bool) {
	if path := r.original(file); path != "" {
		return path, true
	}
	if r.Recursive {
		for _, root := range r.Paths {
			root = strings.TrimSuffix(root, "/") + "/"
			if strings.HasPrefix(file, root) || strings.HasPrefix(file, "./"+root) {
				// pdfgrep adds a slash after a folder that already ends with one.
				return strings.Replace(file, root+"/", root, 1), true
			}
		}
	}
	return "", false
}

func number(text string) (int, bool) {
	n, err := strconv.Atoi(text)
	return n, err == nil && n >= 0 && strconv.Itoa(n) == text
}

// parse reads the whole stdout of one verb.
func (r Request) parse(out string) (Result, error) {
	var res Result
	var err error
	switch r.verb {
	case "search", "matches":
		res.Lines, err = r.parseLines(out)
		sort.SliceStable(res.Lines, func(i, j int) bool { return r.Recursive && res.Lines[i].File < res.Lines[j].File })
	case "count":
		err = r.records(out, func(file, _ string, count int) bool {
			res.Counts = append(res.Counts, FileCount{file, count})
			return true
		})
		sort.SliceStable(res.Counts, func(i, j int) bool { return r.Recursive && res.Counts[i].File < res.Counts[j].File })
	case "pages":
		err = r.records(out, func(file, place string, count int) bool {
			if count == 0 {
				return false
			}
			entry := PageCount{File: file, Label: place, Count: count}
			if !r.Labels {
				page, ok := number(place)
				if !ok || page == 0 {
					return false
				}
				entry.Page, entry.Label = page, ""
			}
			res.Pages = append(res.Pages, entry)
			return true
		})
		sort.SliceStable(res.Pages, func(i, j int) bool { return r.Recursive && res.Pages[i].File < res.Pages[j].File })
	case "files", "without":
		rest := out
		for rest != "" {
			name, tail, found := strings.Cut(rest, "\x00")
			file, ok := r.known(name)
			if !found || !ok {
				return res, errShape
			}
			res.Files, rest = append(res.Files, file), tail
		}
		if r.Recursive {
			sort.Strings(res.Files)
		}
	default:
		if out != "" {
			err = errShape
		}
	}
	return res, err
}

func (r Request) parseLines(out string) ([]Line, error) {
	if out == "" {
		return nil, nil
	}
	body, whole := strings.CutSuffix(out, "\n")
	if !whole {
		return nil, errShape
	}
	var lines []Line
	for text := range strings.SplitSeq(body, "\n") {
		name, rest, found := strings.Cut(text, "\x00")
		if !found {
			switch {
			case len(lines) == 0:
				return nil, errShape
			case r.context() && text == "--":
			default:
				// The match crosses a line break.
				lines[len(lines)-1].Text += "\n" + text
			}
			continue
		}
		file, ok := r.known(name)
		if !ok {
			return nil, errShape
		}
		line, ok := r.place(rest)
		if !ok {
			return nil, errShape
		}
		line.File = file
		lines = append(lines, line)
	}
	return lines, nil
}

// place splits the page from the text. A hyphen follows the page of a context line.
func (r Request) place(rest string) (Line, bool) {
	if r.Labels {
		label, text, found := strings.Cut(rest, separator)
		return Line{Label: label, Text: text}, found && !strings.Contains(text, separator)
	}
	end := strings.IndexAny(rest, separator+"-")
	if end < 0 {
		return Line{}, false
	}
	page, ok := number(rest[:end])
	context := rest[end] == '-'
	return Line{Page: page, Text: rest[end+1:], Context: context}, ok && page > 0 && (!context || r.context())
}

// records reads lines of a file, a page when the verb has one, and a count.
func (r Request) records(out string, add func(file, place string, count int) bool) error {
	for out != "" {
		name, rest, named := strings.Cut(out, "\x00")
		line, tail, whole := strings.Cut(rest, "\n")
		file, ok := r.known(name)
		if !named || !whole || !ok {
			return errShape
		}
		place, digits := "", line
		if r.verb == "pages" {
			// A label can hold the separator, and a count never does.
			end := strings.LastIndex(line, separator)
			if end < 0 {
				return errShape
			}
			place, digits = line[:end], line[end+len(separator):]
		}
		count, valid := number(digits)
		if !valid || !add(file, place, count) {
			return errShape
		}
		out = tail
	}
	return nil
}

// problems reads stderr after an exit 0 or 1. A line that the parts files and folders of sources/pdfgrep-runs.txt do not show is an error.
func (r Request) problems(stderr string) ([]Problem, error) {
	var list []Problem
	for _, line := range stderrLines(stderr) {
		text, ours := strings.CutPrefix(line, linePrefix)
		if !ours {
			return nil, errShape
		}
		problem := Problem{Kind: "unreadable"}
		name := ""
		if path, found := strings.CutPrefix(text, notOpened); found {
			name = path
		} else if path, found := strings.CutPrefix(text, withoutText); found {
			name, problem.Kind = path, "no_text"
		} else if rest, found := strings.CutPrefix(text, pageLost); found {
			page, path, _ := strings.Cut(rest, " of ")
			problem.Page, _ = number(page)
			name, problem.Kind = path, "unreadable_page"
		} else if path, found := strings.CutSuffix(text, ": Permission denied"); found {
			name = path
		}
		file, ok := r.known(name)
		if !ok || problem.Kind == "unreadable_page" && problem.Page == 0 {
			return nil, errShape
		}
		if problem.Kind == "no_text" && !hasEnd(file) {
			problem.Kind = "unreadable"
		}
		// A file that the caller named must open. In a folder, the search goes on without it.
		if named := r.original(name); named != "" && problem.Kind == "unreadable" {
			return nil, &DocumentError{named}
		}
		problem.File = file
		list = append(list, problem)
	}
	return list, nil
}

// tail is the part at the end of a PDF that holds its end mark.
const tail = 1024

// hasEnd reports a PDF with its end mark. A cut linearized file opens without a page, so pdfgrep calls it a file without text.
func hasEnd(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return false
	}
	data, err := io.ReadAll(io.NewSectionReader(file, max(0, info.Size()-tail), tail))
	return err == nil && bytes.Contains(data, []byte("%%EOF"))
}
