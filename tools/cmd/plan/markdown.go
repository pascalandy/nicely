package main

import (
	"strings"

	"github.com/pascalandy/nicely/sdk/markdown"
)

// tableRow returns the cells of a table row, or nil for another line, which
// ends the table. The first row of a table is its header, which it stores in
// header; the delimiter row returns no cells.
func tableRow(line string, header *[]string) (cells []string, isHeader bool) {
	if !strings.HasPrefix(strings.TrimSpace(line), "|") {
		*header = nil
		return nil, false
	}
	cells = markdown.Cells(line)
	switch {
	case *header == nil:
		*header = cells
		return cells, true
	case strings.HasPrefix(strings.TrimSpace(line), "|---"):
		return nil, false
	}
	return cells, false
}

// cellCodes returns the code spans of a cell, or the cell when it has none.
func cellCodes(cell string) []string {
	if spans := markdown.Codes(cell); len(spans) > 0 {
		return spans
	}
	return []string{cell}
}

// The checks of one invocation share immutable parses by content, including linked pages.
var documents = map[string]markdown.Document{}

func pageDocument(source string) markdown.Document {
	doc, ok := documents[source]
	if !ok {
		doc = markdown.Parse(source)
		documents[source] = doc
	}
	return doc
}
