package client

import (
	"bytes"
	"io"
	"os"
	"slices"
	"strings"
)

type table [][]string

func read(path string, max int64) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, invalid
	}
	defer func() { _ = f.Close() }()
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	if e != nil {
		return nil, invalid
	}
	if int64(len(b)) > max {
		return nil, limit
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if len(b) == 0 {
		return nil, invalid
	}
	return b, nil
}

func same(a, b table) bool { return slices.EqualFunc(a, b, slices.Equal[[]string]) }
func (t table) without(name string) table {
	if name == "" {
		return t
	}
	i := slices.Index(t[0], name)
	if i < 0 {
		return t
	}
	out := make(table, len(t))
	for k, row := range t {
		out[k] = slices.Delete(slices.Clone(row), i, i+1)
	}
	return out
}

func (w work) count(d table) error {
	header := false
	for i, row := range d {
		switch row[0] {
		case "!":
			if i != 0 {
				return mismatch
			}
		case "@@":
			if header {
				return mismatch
			}
			header = true
		case "+":
			w.Changed++
		case "+++":
			w.Added++
		case "---":
			w.Removed++
		case "", ":", "...":
		default:
			if !strings.HasSuffix(row[0], "->") {
				return mismatch
			}
			w.Changed++
		}
		if !header && row[0] != "!" {
			return mismatch
		}
	}
	if !header {
		return mismatch
	}
	return nil
}

func output(path string, sep rune) (table, error) {
	b, e := read(path, 16<<20)
	if e != nil {
		return nil, errRuntime
	}
	t, e := parse(b, sep)
	if e != nil {
		return nil, errRuntime
	}
	return t, nil
}

func (w work) diff(a, b, d string, options ...string) (table, error) {
	args := append([]string{"--no-color", "--fail-if-diff"}, options...)
	if e := w.run("diff", d, append(args, a, b)...); e != nil {
		return nil, e
	}
	return output(d, ',')
}

func (w work) process() ([]byte, error) {
	op := strings.TrimPrefix(w.call.Path, "daff ")
	if e := w.chooseOutput(op); e != nil {
		return nil, e
	}
	var paths []string
	var tables []table
	for i, p := range w.call.Args[:len(w.call.Args)-1] {
		path := w.path([]string{"a.csv", "b.csv", "c.csv"}[i])
		t, e := w.snapshot(p, path)
		if e != nil {
			return nil, e
		}
		paths = append(paths, path)
		tables = append(tables, t)
	}
	a := paths[0]
	d := w.path("diff.csv")
	out := w.path("out.csv")
	w.Rows = len(tables[0]) - 1
	switch op {
	case "diff", "html":
		opts, e := w.options(tables)
		if e != nil {
			return nil, e
		}
		delta, e := w.diff(a, paths[1], d, opts...)
		if e != nil {
			return nil, e
		}
		if e = w.count(delta); e != nil {
			return nil, errRuntime
		}
		if e = w.run("patch", out, a, d); e != nil {
			return nil, e
		}
		patched, e := output(out, ',')
		if e != nil {
			return nil, e
		}
		w.Different = w.different(tables[0], tables[1], delta)
		w.RoundTrip = same(patched, tables[1]) && fits(tables[0], delta, patched)
		w.Rows = len(tables[1]) - 1
		if op == "html" {
			return w.render(d)
		}
		return encode(delta, w.OutputFormat)
	case "render":
		if e := w.count(tables[0]); e != nil {
			return nil, e
		}
		return w.render(a)
	case "patch":
		if e := w.count(tables[1]); e != nil {
			return nil, e
		}
		if e := w.run(op, out, paths...); e != nil {
			return nil, e
		}
	case "merge":
		if e := w.run(op, out, paths...); e != nil {
			return nil, e
		}
		delta, e := w.diff(a, out, d)
		if e != nil {
			return nil, e
		}
		if e = w.count(delta); e != nil {
			return nil, errRuntime
		}
	case "copy":
		// Daff 1.4.2 uses U+1F4A9 for PSV. Encode the verified CSV as pipe-separated text.
		if w.OutputFormat != "psv" {
			out = w.path("out." + w.OutputFormat)
		}
		fallthrough
	case "trim":
		if e := w.run(op, out, a); e != nil {
			return nil, e
		}
	default:
		return nil, invalid
	}
	sep := ','
	if op == "copy" && w.OutputFormat != "psv" {
		sep = delimiters[w.OutputFormat]
	}
	result, e := output(out, sep)
	if e != nil {
		return nil, e
	}
	if op == "trim" && !validTrim(tables[0], result) || op == "merge" && !validMerge(tables, result) {
		return nil, lossy
	}
	if op == "copy" && !same(result, tables[0]) {
		return nil, lossy
	}
	w.Rows = len(result) - 1
	if op == "patch" {
		if !fits(tables[0], tables[1], result) {
			return nil, mismatch
		}
		w.OrderVerified = completeOrder(tables[1], result)
	}
	return encode(result, w.OutputFormat)
}

func (w work) render(d string) ([]byte, error) {
	path := w.path("page.html")
	if e := w.run("render", path, d); e != nil {
		return nil, e
	}
	b, e := read(path, 16<<20)
	if e != nil || !bytes.Contains(b, []byte("<head>")) || !bytes.Contains(b, []byte("<table>")) || !bytes.HasSuffix(bytes.TrimSpace(b), []byte("</html>")) {
		return nil, errRuntime
	}
	// Keep the upstream escaped cells and allow only inline styling.
	policy := []byte(`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">`)
	return bytes.Replace(b, []byte("<head>"), append([]byte("<head>"), policy...), 1), nil
}
