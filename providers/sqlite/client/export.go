package client

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
	"unicode"
)

func countRows(path string, each func(columns []string, row map[string]any)) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	return decode(bufio.NewReader(f), each)
}

// broken reports a control character in a name or a value. The markdown format breaks the line at each of them.
func broken(names []string, row map[string]any) bool {
	for _, name := range names {
		if value, _ := row[name].(string); strings.ContainsFunc(name+value, unicode.IsControl) {
			return true
		}
	}
	return false
}

// checkExport reads the whole file again, refuses a file that ends inside a row, and gives the count of its rows. A statement with random() can give another count
// than the first pass. In the tabs and markdown formats a line break in a value makes more lines than rows. The count of the
// first pass is then the maximum.
func checkExport(path string, e Export, want int, breaks bool) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	r, got := bufio.NewReader(f), 0
	switch e.Format {
	case "json":
		got, err = decode(r, func([]string, map[string]any) {})
	case "csv":
		got, err = countCSV(r)
	default:
		got, err = countLines(r, e.Format)
	}
	if err == nil && got == 0 {
		return 0, fail(CodeNoResult, "no_result", e.Output)
	}
	got -= headLines(e)
	if breaks && (e.Format == "tabs" || e.Format == "markdown") {
		got = min(got, want)
	}
	if err != nil || got <= 0 {
		return 0, errors.Join(errShape, err)
	}
	return got, nil
}

func headLines(e Export) int {
	switch {
	case e.Format == "json" || e.NoHeader:
		return 0
	case e.Format == "markdown":
		return 2
	}
	return 1
}

// countCSV counts the line ends outside quotes, so a row with one empty value counts too.
func countCSV(r *bufio.Reader) (int, error) {
	for n, quoted, last := 0, false, byte('\n'); ; {
		b, err := r.ReadByte()
		switch {
		case errors.Is(err, io.EOF) && (quoted || last != '\n'):
			return n, errShape
		case errors.Is(err, io.EOF):
			return n, nil
		case err != nil:
			return n, err
		case b == '"':
			quoted = !quoted
		case b == '\n' && !quoted:
			n++
		}
		last = b
	}
}

// countLines gives an error for a last line without its end.
func countLines(r *bufio.Reader, format string) (int, error) {
	for n := 0; ; {
		line, err := r.ReadString('\n')
		if line != "" && (format != "html" || strings.HasPrefix(line, "<tr>")) {
			n++
		}
		if errors.Is(err, io.EOF) && line == "" {
			return n, nil
		} else if err != nil {
			return n, err
		}
	}
}
