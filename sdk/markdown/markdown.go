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
	backticks = regexp.MustCompile("`+")
	Link      = regexp.MustCompile(`\]\(([^)\s]+)\)`)
)

// CodeSpans gives the byte range of each span, including its delimiters.
func CodeSpans(text string) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		runs := backticks.FindAllStringIndex(text, -1)
		// Index the next run of each width so unmatched markers never rescan a long line.
		next := make([]int, len(runs))
		byWidth := map[int]int{}
		for i := len(runs) - 1; i >= 0; i-- {
			width := runs[i][1] - runs[i][0]
			next[i] = byWidth[width]
			byWidth[width] = i
		}
		for i := 0; i < len(runs); i++ {
			if closeAt := next[i]; closeAt != 0 {
				if !yield(runs[i][0], runs[closeAt][1]) {
					return
				}
				i = closeAt
			}
		}
	}
}

// WithoutCode removes inline code from prose before checks read links and punctuation.
func WithoutCode(text string) string {
	var b strings.Builder
	from := 0
	for start, end := range CodeSpans(text) {
		b.WriteString(text[from:start])
		from = end
	}
	if from == 0 {
		return text
	}
	b.WriteString(text[from:])
	return b.String()
}

// Codes returns the code spans of a cell in document order.
func Codes(cell string) []string {
	var values []string
	for start, end := range CodeSpans(cell) {
		values = append(values, strings.Trim(cell[start:end], "`"))
	}
	return values
}
