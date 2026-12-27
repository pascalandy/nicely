// Package markdown reads the line-oriented Markdown used by Nicely checks.
package markdown

import (
	"iter"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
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

// Lines yields each physical source line once.
func Lines(source string) iter.Seq[Line] {
	return func(yield func(Line) bool) {
		for _, l := range parse(source) {
			if l.Raw != "" && !yield(l) {
				return
			}
		}
	}
}

// Reader follows one document. Use NewReader when the complete source is available.
type Reader struct {
	lines  []Line
	offset int
	prefix strings.Builder
}

func NewReader(source string) Reader { return Reader{lines: parse(source)} }

// Next preserves the caller's line ending. A zero Reader parses the prefix seen so far.
func (r *Reader) Next(raw string) Line {
	lines := r.lines
	if lines == nil {
		r.prefix.WriteString(raw)
		if !strings.HasSuffix(raw, "\n") {
			r.prefix.WriteByte('\n')
		}
		lines = parse(r.prefix.String())
	}
	line := lines[r.offset]
	r.offset++
	line.Raw = raw
	return line
}

// Goldmark drops fence delimiters from the AST, including both lines of an empty block.
// Capture their positions while Goldmark resolves the enclosing lists, quotes and HTML.
type blocks struct{ parser.BlockParser }

var lineKey = parser.NewContextKey()

// Register ahead of the default ATX and fence parsers, at priorities 600 and 700.
var document = goldmark.New(goldmark.WithExtensions(extension.Table), goldmark.WithParserOptions(parser.WithBlockParsers(
	util.Prioritized(blocks{parser.NewATXHeadingParser()}, 599),
	util.Prioritized(blocks{parser.NewFencedCodeBlockParser()}, 699),
)))

func (f blocks) Open(parent ast.Node, r text.Reader, ctx parser.Context) (ast.Node, parser.State) {
	i, _ := r.Position()
	node, state := f.BlockParser.Open(parent, r, ctx)
	lines := ctx.Get(lineKey).([]Line)
	switch block := node.(type) {
	case *ast.Heading:
		if parent.Kind() == ast.KindDocument {
			lines[i].Level = block.Level
			if block.Lines().Len() > 0 {
				seg := block.Lines().At(0)
				lines[i].Title = strings.TrimSpace(string(seg.Value(r.Source())))
			}
		}
	case *ast.FencedCodeBlock:
		lines[i].Kind = Open
		if block.Info != nil && parent.Kind() == ast.KindDocument {
			lines[i].Info = string(block.Info.Segment.Value(r.Source()))
		}
	}
	return node, state
}

func (f blocks) Continue(node ast.Node, r text.Reader, ctx parser.Context) parser.State {
	i, _ := r.Position()
	state := f.BlockParser.Continue(node, r, ctx)
	if node.Kind() != ast.KindFencedCodeBlock {
		return state
	}
	lines := ctx.Get(lineKey).([]Line)
	lines[i].Kind = Body
	if state == parser.Close {
		lines[i].Kind = Close
	}
	return state
}

func parse(source string) []Line {
	parts := strings.SplitAfter(source, "\n")
	lines := make([]Line, len(parts))
	for i, raw := range parts {
		lines[i] = Line{Number: i + 1, Raw: raw}
	}
	ctx := parser.NewContext()
	ctx.Set(lineKey, lines)
	document.Parser().Parse(text.NewReader([]byte(source)), parser.WithContext(ctx))
	return lines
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
