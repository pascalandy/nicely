package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	table "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Cells reads one physical row. Goldmark pads or truncates body rows to the header width.
// Use the row as a header so a missing or surplus field remains visible to validation.
func Cells(row string) []string {
	row = strings.TrimSpace(row)
	inner := strings.TrimPrefix(row, "|")
	if !strings.HasSuffix(inner, `\|`) {
		inner = strings.TrimSuffix(inner, "|")
	}
	width := 1 + strings.Count(inner, "|") - strings.Count(inner, `\|`)
	data := []byte("| " + inner + " |\n" + strings.Repeat("|---", width) + "|\n")
	doc := ast.NewDocument()
	para := ast.NewParagraph()
	doc.AppendChild(doc, para)
	para.Lines().Append(text.NewSegment(0, len(inner)+5))
	para.Lines().Append(text.NewSegment(len(inner)+5, len(data)))
	extension.NewTableParagraphTransformer().Transform(para, text.NewReader(data), parser.NewContext())
	t, ok := doc.FirstChild().(*table.Table)
	if !ok {
		return []string{row}
	}
	var values []string
	for c := t.FirstChild().FirstChild(); c != nil; c = c.NextSibling() {
		seg := c.Lines().At(0)
		values = append(values, string(seg.Value(data)))
	}
	return values
}
