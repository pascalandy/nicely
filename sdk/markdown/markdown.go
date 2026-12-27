// Package markdown reads the line-oriented Markdown used by Nicely checks.
package markdown

import (
	"bytes"
	"iter"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	table "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// A Line holds the source position and the content of one Markdown block line.
type Line struct {
	Number int
	Kind   Kind
	Text   string
	Level  int
	Title  string
	Fence  Marker
	Info   string
}

type Kind uint8

const (
	Prose Kind = iota
	Heading
	TableRow
	Code
	HTML
	Frontmatter
)

// Marker distinguishes a fenced code line from indented code.
type Marker uint8

const (
	Unfenced Marker = iota
	Open
	Body
	Close
)

func (l Line) Visible() bool          { return l.Kind == Prose || l.Kind == Heading || l.Kind == TableRow }
func (l Line) Section(depth int) bool { return l.Kind == Heading && l.Level <= depth }
func (l Line) Content() string        { return strings.TrimRight(l.Text, "\r\n") }

// Document stores one parse, shared by all checks of the same source.
type Document struct{ lines []Line }

// Lines keeps hidden positions as blank boundaries. Only explicit requests expose their content.
func Lines(doc Document, include ...Kind) iter.Seq[Line] {
	return func(yield func(Line) bool) {
		for _, line := range doc.lines {
			if !line.Visible() && !slices.Contains(include, line.Kind) {
				line = Line{Number: line.Number, Kind: line.Kind}
			}
			if !yield(line) {
				return
			}
		}
	}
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
			lines[i].Kind = Heading
			lines[i].Level = block.Level
			if block.Lines().Len() > 0 {
				seg := block.Lines().At(0)
				lines[i].Title = strings.TrimSpace(string(seg.Value(r.Source())))
			}
		}
	case *ast.FencedCodeBlock:
		lines[i].Kind = Code
		lines[i].Fence = Open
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
	lines[i].Kind = Code
	if state == parser.Close {
		lines[i].Fence = Close
	} else {
		lines[i].Fence = Body
		seg := node.Lines().At(node.Lines().Len() - 1)
		lines[i].Text = string(seg.Value(r.Source()))
	}
	return state
}

// Parse removes YAML frontmatter before block parsing and retains original line numbers.
func Parse(source string) Document {
	parts := strings.SplitAfter(source, "\n")
	lines := make([]Line, len(parts))
	for i, raw := range parts {
		lines[i] = Line{Number: i + 1, Text: raw}
	}
	start := 0
	if lines[0].Content() == "---" {
		for i := 1; i < len(lines); i++ {
			if end := lines[i].Content(); end == "---" || end == "..." {
				start = i + 1
				break
			}
		}
	}
	for i := range start {
		lines[i].Kind = Frontmatter
		source = source[len(lines[i].Text):]
	}
	if start < len(lines) {
		parseBlocks(lines[start:], []byte(source))
	}
	return Document{lines: lines}
}

func parseBlocks(lines []Line, data []byte) {
	ctx := parser.NewContext()
	ctx.Set(lineKey, lines)
	offsets := make([]int, len(lines))
	for i := 1; i < len(lines); i++ {
		offsets[i] = offsets[i-1] + len(lines[i-1].Text)
	}
	index := func(pos int) int { return sort.Search(len(offsets), func(i int) bool { return offsets[i] > pos }) - 1 }
	root := document.Parser().Parse(text.NewReader(data), parser.WithContext(ctx))
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.CodeBlock, *ast.HTMLBlock:
			for i := 0; i < node.Lines().Len(); i++ {
				seg := node.Lines().At(i)
				l := &lines[index(seg.Start)]
				l.Kind = HTML
				if node.Kind() == ast.KindCodeBlock {
					l.Kind = Code
					l.Text = string(seg.Value(data))
				}
			}
			if h, ok := n.(*ast.HTMLBlock); ok && h.HasClosure() {
				lines[index(h.ClosureLine.Start)].Kind = HTML
			}
		case *table.TableCell:
			if n.Lines().Len() > 0 {
				i := index(n.Lines().At(0).Start)
				lines[i].Kind = TableRow
				if n.Parent().Kind() == table.KindTableHeader && i+1 < len(lines) {
					lines[i+1].Kind = TableRow
				}
			}
		case *ast.RawHTML:
			if n.Segments.Len() == 0 {
				return ast.WalkContinue, nil
			}
			first := n.Segments.At(0)
			if !bytes.HasPrefix(first.Value(data), []byte("<!--")) {
				return ast.WalkContinue, nil
			}
			for j := 0; j < n.Segments.Len(); j++ {
				seg := n.Segments.At(j)
				i := index(seg.Start)
				line := &lines[i]
				from, to := seg.Start-offsets[i], seg.Stop-offsets[i]
				line.Text = line.Text[:from] + strings.Repeat(" ", to-from) + line.Text[to:]
			}
		}
		return ast.WalkContinue, nil
	})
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
