// Package specdoc reads the tables of the reference docs, so that tests can
// check that the code and the spec agree.
package specdoc

import (
	"fmt"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/markdown"
)

// Tables returns the body rows of every table in the section whose title
// starts with heading. Cells lose their surrounding spaces.
func Tables(path, heading string) ([][][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tables [][][]string
	inSection, inTable := false, false
	for l := range markdown.Lines(markdown.Parse(string(data))) {
		if l.Level == 2 || l.Level == 1 && l.Number == 1 {
			inSection = strings.HasPrefix(l.Title, heading)
		}
		line := strings.TrimSpace(l.Text)
		isRow := inSection && l.Visible() && strings.HasPrefix(line, "|")
		switch {
		case isRow && !inTable:
			tables = append(tables, nil)
		case isRow && !strings.HasPrefix(line, "|---"):
			tables[len(tables)-1] = append(tables[len(tables)-1], markdown.Cells(line))
		}
		inTable = isRow
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("%s: no table under %q", path, heading)
	}
	return tables, nil
}

// Backticked returns the code spans of a cell, such as -h and --help in
// "`-h`, `--help`".
func Backticked(cell string) []string {
	return markdown.Codes(cell)
}

// Block returns the lines of the first fenced code block in the section
// whose title starts with heading.
func Block(path, heading string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lines []string
	inSection := false
	for l := range markdown.Lines(markdown.Parse(string(data)), markdown.Code) {
		if l.Level == 2 || l.Level == 1 && l.Number == 1 {
			inSection = strings.HasPrefix(l.Title, heading)
		}
		if !inSection {
			continue
		}
		switch l.Fence {
		case markdown.Close:
			return lines, nil
		case markdown.Body:
			lines = append(lines, strings.TrimRight(l.Text, "\r\n"))
		}
	}
	return nil, fmt.Errorf("%s: no code block under %q", path, heading)
}
