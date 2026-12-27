package client

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var delimiters = map[string]rune{"csv": ',', "tsv": '\t', "ssv": ';', "psv": '|'}

func extension(path string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
}
func (w work) bad(cause string, line int) error { w.Cause = cause; w.Line = line; return invalid }
func (w work) chooseOutput(op string) error {
	ext := extension(w.call.Args[len(w.call.Args)-1])
	f, set := w.call.Flags["output-format"]
	if !set {
		f = ext
	}
	html := op == "html" || op == "render"
	if !set && ext == "" {
		if html {
			f = "html"
		} else {
			f = "csv"
			if op == "copy" {
				f = "tsv"
			}
		}
	}
	if ext != "" && ext != f || html && f != "html" || !html && delimiters[f] == 0 {
		w.Cause = "format"
		return destination
	}
	w.OutputFormat = f
	return nil
}

func (w work) inputFormat(p string, b []byte) (string, error) {
	if f, ok := w.call.Flags["input-format"]; ok {
		if delimiters[f] == 0 {
			return "", w.bad("format", 1)
		}
		return f, nil
	}
	line, _, _ := bytes.Cut(b, []byte("\n"))
	found := ""
	for name, sep := range delimiters {
		rd := csv.NewReader(bytes.NewReader(line))
		rd.Comma = sep
		row, e := rd.Read()
		if e == nil && len(row) > 1 {
			if found != "" {
				return "", w.bad("format", 1)
			}
			found = name
		}
	}
	if found != "" {
		return found, nil
	}
	ext := extension(p)
	if delimiters[ext] != 0 {
		return ext, nil
	}
	return "", w.bad("format", 1)
}

func encode(t table, f string) ([]byte, error) {
	var b bytes.Buffer
	wr := csv.NewWriter(&b)
	wr.Comma = delimiters[f]
	if e := wr.WriteAll(t); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}

func (w work) snapshot(p, path string) (table, error) {
	w.Column = p
	raw, e := read(p, 4<<20)
	if e != nil {
		if errors.Is(e, invalid) {
			return nil, w.bad("empty", 1)
		}
		return nil, e
	}
	i := 0
	for line := range bytes.SplitSeq(raw, []byte("\n")) {
		i++
		if !utf8.Valid(line) {
			return nil, w.bad("encoding", i)
		}
		if bytes.IndexByte(line, 0) >= 0 {
			return nil, w.bad("nul", i)
		}
	}
	f, e := w.inputFormat(p, raw)
	if e != nil {
		return nil, e
	}
	if w.InputFormat == "" {
		w.InputFormat = f
	} else if w.InputFormat != f {
		w.InputFormat = "mixed"
	}
	t, e := parse(raw, delimiters[f])
	if e != nil {
		var pe *csv.ParseError
		if errors.As(e, &pe) {
			cause := "quote"
			if errors.Is(pe, csv.ErrFieldCount) {
				cause = "width"
			}
			return nil, w.bad(cause, pe.Line)
		}
		if errors.Is(e, invalid) {
			return nil, w.bad("empty", 1)
		}
		return nil, e
	}
	if len(t) == 1 && len(t[0]) == 1 && strings.ContainsAny(t[0][0], " \t") && !bytes.Contains(raw, []byte("\n")) {
		return nil, w.bad("header", 1)
	}
	b, e := encode(t, "csv")
	if e != nil {
		return nil, e
	}
	return t, os.WriteFile(path, b, 0o600)
}

func parse(b []byte, sep rune) (table, error) {
	rd := csv.NewReader(bytes.NewReader(b))
	rd.Comma = sep
	var t table
	for {
		row, e := rd.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		if (len(t)+1)*len(row) > 200000 {
			return nil, limit
		}
		t = append(t, row)
	}
	if len(t) == 0 {
		return nil, invalid
	}
	return t, nil
}
