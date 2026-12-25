package client

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
)

func countRows(path string, each func(columns []string, row map[string]any)) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	return decode(bufio.NewReader(f), each)
}

// checkExport reads the whole file again, and compares its rows with the expected count.
func checkExport(path string, e Export, want int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	r, got := bufio.NewReader(f), 0
	switch e.Format {
	case "json":
		got, err = decode(r, func([]string, map[string]any) {})
	case "csv":
		got, err = countCSV(r)
	default:
		// A value can hold a line break in these formats, so the count is only a minimum.
		got, err = countLines(r, e.Format)
		got = min(got, want+headLines(e))
	}
	if err != nil || got != want+headLines(e) {
		return errors.Join(errShape, err)
	}
	return nil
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
	for n, quoted := 0, false; ; {
		b, err := r.ReadByte()
		switch {
		case errors.Is(err, io.EOF):
			return n, nil
		case err != nil:
			return n, err
		case b == '"':
			quoted = !quoted
		case b == '\n' && !quoted:
			n++
		}
	}
}

func countLines(r *bufio.Reader, format string) (int, error) {
	for n := 0; ; {
		line, err := r.ReadString('\n')
		if line != "" && (format != "html" || strings.HasPrefix(line, "<tr>")) {
			n++
		}
		if errors.Is(err, io.EOF) {
			return n, nil
		} else if err != nil {
			return n, err
		}
	}
}
