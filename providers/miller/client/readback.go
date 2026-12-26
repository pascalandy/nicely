package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// oneTable lists the formats with one line of names for all records.
func oneTable(format string) bool { return format == "csv" || format == "tsv" }

// forPeople lists the formats that align a table for a person. A space between words is normal there.
func forPeople(format string) bool {
	return slices.Contains([]string{"pprint", "box", "markdown"}, format)
}

// copyOptions make a copy that keeps each value as its exact text.
var copyOptions = []string{"--ojsonl", "--jvquoteall"}

// guarded writes the file and a copy of its records in the same run, then compares both.
func (c Client) guarded(ctx context.Context, call provider.Call, p plan, stage string) error {
	return private(func(dir string) error {
		copied := filepath.Join(dir, "copy")
		args := slices.Concat(p.args(p.to, nil), []string{"then", "flatten", "then", "tee"}, copyOptions, []string{copied})
		if err := c.write(ctx, call, p, args, stage); err != nil {
			return err
		}
		return c.sameRecords(ctx, call, p, []string{stage}, []string{copied})
	})
}

// private gives work a folder that nobody else can read, and removes it.
func private(work func(dir string) error) error {
	dir, err := os.MkdirTemp("", "ncly-miller-")
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return work(dir)
}

// sameRecords reads the written files with mlr, and compares each one with its copy.
// mlr exits 0 after it wrote a file that no program can read back (sources/miller-format-runs.txt).
func (c Client) sameRecords(ctx context.Context, call provider.Call, p plan, written, copies []string) error {
	if forPeople(p.to) {
		return p.compareAll(copies, nil)
	}
	return private(func(dir string) error {
		links := make([]string, len(written))
		for i, path := range written {
			// The link has no extension, because mlr would unpack a file named .gz.
			links[i] = filepath.Join(dir, strconv.Itoa(i+1))
			full, err := filepath.Abs(path)
			if err == nil {
				err = os.Symlink(full, links[i])
			}
			if err != nil {
				return drift(err.Error())
			}
		}
		got, end := io.Pipe()
		result := make(chan error, 1)
		go func() {
			err := p.compareAll(copies, &numbered{dec: json.NewDecoder(got)})
			_, _ = io.Copy(io.Discard, got)
			result <- err
		}()
		_, err := c.exec(ctx, call, c.program(p.readArgs(links), p.input(), end))
		_ = end.Close()
		same := <-result
		if err != nil {
			return err
		}
		return same
	})
}

func (c Client) write(ctx context.Context, call provider.Call, p plan, args []string, stage string) error {
	end, problem, err := wrap.StreamFile(ctx, call, c.program(args, p.input(), nil), stage)
	if problem != nil {
		return &WrapError{*problem}
	}
	if err != nil {
		return err
	}
	if err := p.ended(end); err != nil {
		return err
	}
	return notEmpty(stage)
}

// readArgs reads all files in one run. Each record comes with the number of its file.
func (p plan) readArgs(paths []string) []string {
	args := append([]string{"--norc", "-M", "--no-shell"}, formatOption("i", p.to)...)
	if text, _ := p.separator(); text != "" { // prepare refused a wrong one
		args = append(args, "--ifs="+text)
	}
	if p.headerless() {
		args = append(args, "--implicit-csv-header")
	}
	args = append(append(args, copyOptions...), "--no-auto-unflatten")
	for _, path := range paths {
		args = append(args, "--from", path)
	}
	return append(args, "put", "-q", `emit mapsum({"file": FILENUM}, {"record": $*})`)
}

func (p plan) headerless() bool {
	return p.Flags["headerless-output"] == "true" && slices.Contains([]string{"csv", "csvlite", "tsv", "tsvlite"}, p.to)
}

// rows returns the next record, or io.EOF.
type rows func() (row, error)

func readRows(r io.Reader) rows {
	dec := json.NewDecoder(r)
	return func() (row, error) { return readRow(dec) }
}

// numbered splits the answer of readArgs into the records of each file.
type numbered struct {
	dec    *json.Decoder
	number string
	next   row
	err    error
	loaded bool
}

func (n *numbered) file(number int) rows {
	return func() (row, error) {
		if !n.loaded {
			n.number, n.next, n.err = readNumbered(n.dec)
			n.loaded = true
		}
		if n.err != nil {
			return row{}, n.err
		}
		if n.number != strconv.Itoa(number) {
			return row{}, io.EOF
		}
		n.loaded = false
		return n.next, nil
	}
}

func readNumbered(dec *json.Decoder) (number string, r row, err error) {
	for _, want := range []json.Token{json.Delim('{'), "file", nil, "record"} {
		token, err := dec.Token()
		if err != nil {
			return "", r, err
		}
		if want == nil {
			number, _ = token.(string)
		} else if token != want {
			return "", r, drift("mlr gave no number of a file")
		}
	}
	if r, err = readRow(dec); err == nil {
		_, err = dec.Token()
	}
	return number, r, err
}

// row is one flat record. Miller reads the line break of Windows as a line feed, so both count as the same text.
type row struct{ names, values []string }

func readRow(dec *json.Decoder) (row, error) {
	var r row
	if _, err := dec.Token(); err != nil {
		return r, err
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return r, err
		}
		var value string
		if err := dec.Decode(&value); err != nil {
			return r, err
		}
		text, ok := name.(string)
		if !ok {
			return r, drift("a record of mlr is not a JSON object")
		}
		r.names, r.values = append(r.names, lineFeeds(text)), append(r.values, lineFeeds(value))
	}
	_, err := dec.Token()
	return r, err
}

func lineFeeds(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

// columns holds the names of the first record of a table.
type columns struct {
	names []string
	set   bool
}

// fit fills the last fields of a short record, as mlr does. It refuses each other record that differs from the first one.
func (c *columns) fit(r *row) error {
	if !c.set {
		c.names, c.set = r.names, true
	}
	if len(r.names) > len(c.names) || !slices.Equal(r.names, c.names[:len(r.names)]) {
		return &Error{Code: CodeMixedFields}
	}
	for _, name := range c.names[len(r.names):] {
		r.names, r.values = append(slices.Clip(r.names), name), append(r.values, "")
	}
	return nil
}

// compareAll compares each copy with the records of the written file that has its number.
func (p plan) compareAll(copies []string, got *numbered) error {
	for i, path := range copies {
		f, err := os.Open(path)
		if err != nil {
			return drift(err.Error())
		}
		var actual rows
		if got != nil {
			actual = got.file(i + 1)
		}
		err = p.compare(readRows(f), actual)
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// compare refuses a file whose records are not the records of the result. A format for people has no second reader.
func (p plan) compare(want, got rows) error {
	table, fits, some := columns{}, true, false
	for {
		w, err := want()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return drift(err.Error())
		}
		some = some || len(w.names) > 0
		if oneTable(p.to) {
			if err := table.fit(&w); err != nil {
				return err
			}
		}
		if got == nil {
			fits = fits && !slices.ContainsFunc(slices.Concat(w.names, w.values), func(text string) bool { return strings.ContainsAny(text, "\r\n") })
			continue
		}
		if fits {
			g, err := got()
			fits = err == nil && slices.Equal(w.values, g.values) && (p.to == "nidx" || p.headerless() || slices.Equal(w.names, g.names))
		}
	}
	if !some {
		return &Error{Code: CodeEmptyOutput}
	}
	if fits && got != nil {
		_, err := got()
		fits = errors.Is(err, io.EOF)
	}
	if !fits {
		return &Error{Code: CodeUnsupportedValue, Detail: p.to}
	}
	return nil
}

// copyParts splits the records to JSON Lines, and refuses names that do not fit one table before mlr writes the real files.
// When a writer of split fails, mlr exits 0, exits 1, or never ends.
func (c Client) copyParts(ctx context.Context, call provider.Call, p plan, dir string) error {
	if nested(p.to) {
		return nil
	}
	if _, err := c.answer(ctx, call, p, append(slices.Clone(copyOptions), "--folder", dir)); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := checkColumns(filepath.Join(dir, e.Name()), oneTable(p.to)); err != nil {
			return err
		}
	}
	return nil
}

// checkColumns refuses a file whose records have no field, and for one table a record with other names.
func checkColumns(path string, one bool) error {
	f, err := os.Open(path)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	next, table, some := readRows(f), columns{}, false
	for {
		r, err := next()
		if errors.Is(err, io.EOF) {
			if !some {
				return &Error{Code: CodeEmptyOutput}
			}
			return nil
		}
		if err != nil {
			return drift(err.Error())
		}
		some = some || len(r.names) > 0
		if one {
			if err := table.fit(&r); err != nil {
				return err
			}
		}
	}
}

// sameParts compares each written file with its copy. The names of both differ only in their extension.
func (c Client) sameParts(ctx context.Context, call provider.Call, p plan, folder, dir string) error {
	if nested(p.to) {
		return nil
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return drift(err.Error())
	}
	var written, copies []string
	for _, e := range entries {
		written = append(written, filepath.Join(folder, e.Name()))
		copies = append(copies, filepath.Join(dir, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))+".jsonl"))
	}
	return c.sameRecords(ctx, call, p, written, copies)
}
