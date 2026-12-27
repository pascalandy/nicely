// Package markdown reads the line-oriented Markdown used by Nicely checks.
package markdown

import (
	"iter"
	"regexp"
	"strings"
)

// A Line retains its source text, including any line ending.
type Line struct {
	Number int
	Raw    string
	Kind   Kind
	Level  int
	Title  string
	Info   string
}

// Kind distinguishes prose from each part of a fenced block.
type Kind uint8

const (
	Prose Kind = iota
	Open
	Body
	Close
)

// Section reports a heading that starts or ends a section at depth.
func (l Line) Section(depth int) bool { return l.Level > 0 && l.Level <= depth }

// Lines reads source lines in order, including quoted lines as ordinary text.
func Lines(text string) iter.Seq[Line] {
	return func(yield func(Line) bool) {
		var r Reader
		for raw := range strings.Lines(text) {
			if !yield(r.Next(raw)) {
				return
			}
		}
	}
}

// A Reader tracks one document. Its zero value starts outside code.
type Reader struct {
	number int
	marker string
}

// Next reads one line with or without its line ending.
func (r *Reader) Next(raw string) Line {
	r.number++
	l := Line{Raw: raw, Number: r.number}
	text := strings.TrimLeft(raw, " ")
	if r.marker != "" {
		l.Kind = Body
	}
	if len(raw)-len(text) > 3 || text == "" || !strings.ContainsAny(text[:1], "#~`") {
		return l
	}
	mark := text[:1]
	n := len(text) - len(strings.TrimLeft(text, mark))
	tail := strings.Trim(text[n:], " \t\r\n")
	switch {
	case r.marker != "":
		if strings.HasPrefix(text, r.marker) && tail == "" {
			l.Kind = Close
			r.marker = ""
		}
	case n >= 3 && (mark == "~" || mark == "`" && !strings.Contains(tail, "`")):
		r.marker = text[:n]
		l.Kind = Open
		l.Info = tail
	case mark == "#" && n <= 6 && (len(text) == n || strings.ContainsAny(text[n:n+1], " \t\r\n")):
		l.Level = n
		l.Title = tail
	}
	return l
}

// Cells splits a pipe-delimited row, retaining empty cells at either edge.
func Cells(row string) []string {
	row = strings.TrimSpace(row)
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|"), "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

var (
	CodeSpan = regexp.MustCompile("`([^`\\n]+)`")
	Link     = regexp.MustCompile(`\]\(([^)\s]+)\)`)
)

// Codes returns the code spans of a cell in document order.
func Codes(cell string) []string {
	var values []string
	for _, m := range CodeSpan.FindAllStringSubmatch(cell, -1) {
		values = append(values, m[1])
	}
	return values
}
