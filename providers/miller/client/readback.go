package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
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

// guarded writes the file, then reads it with mlr and compares it with a copy in JSON Lines from the same run.
// mlr exits 0 after it wrote a file that no program can read back (sources/miller-format-runs.txt).
func (c Client) guarded(ctx context.Context, call provider.Call, p plan, stage string) error {
	dir, err := os.MkdirTemp("", "ncly-miller-")
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = os.RemoveAll(dir) }()
	copied, written := filepath.Join(dir, "copy"), filepath.Join(dir, "written")
	if err := c.write(ctx, call, p, append(p.args(p.to, nil), "then", "flatten", "then", "tee", "--ojsonl", "--jvquoteall", copied), stage); err != nil {
		return err
	}
	want, err := os.Open(copied)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = want.Close() }()
	if forPeople(p.to) {
		return p.compare(want, nil)
	}
	// The link has no extension, because mlr would unpack a file named .gz.
	full, err := filepath.Abs(stage)
	if err == nil {
		err = os.Symlink(full, written)
	}
	if err != nil {
		return drift(err.Error())
	}
	got, end := io.Pipe()
	result := make(chan error, 1)
	go func() {
		err := p.compare(want, got)
		_, _ = io.Copy(io.Discard, got)
		result <- err
	}()
	_, err = c.exec(ctx, call, c.program(p.readArgs(written), p.input(), end))
	_ = end.Close()
	same := <-result
	if err != nil {
		return err
	}
	return same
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

func (p plan) readArgs(path string) []string {
	args := append([]string{"--norc", "-M", "--no-shell"}, formatOption("i", p.to)...)
	if text, _ := p.separator(); text != "" { // prepare refused a wrong one
		args = append(args, "--ifs="+text)
	}
	if p.headerless() {
		args = append(args, "--implicit-csv-header")
	}
	return append(args, "--ojsonl", "--jvquoteall", "--no-auto-unflatten", "--from", path, "cat")
}

func (p plan) headerless() bool {
	return p.Flags["headerless-output"] == "true" && slices.Contains([]string{"csv", "csvlite", "tsv", "tsvlite"}, p.to)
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

// compare refuses a file whose records are not the records of the result. It gets no second reader for a format for people.
func (p plan) compare(want, got io.Reader) error {
	expected, table, fits, some := json.NewDecoder(want), columns{}, true, false
	var actual *json.Decoder
	if got != nil {
		actual = json.NewDecoder(got)
	}
	for {
		w, err := readRow(expected)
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
		if actual == nil {
			fits = fits && !slices.ContainsFunc(slices.Concat(w.names, w.values), func(text string) bool { return strings.ContainsAny(text, "\r\n") })
			continue
		}
		if fits {
			g, err := readRow(actual)
			fits = err == nil && slices.Equal(w.values, g.values) && (p.to == "nidx" || p.headerless() || slices.Equal(w.names, g.names))
		}
	}
	if !some {
		return &Error{Code: CodeEmptyOutput}
	}
	if fits && actual != nil {
		_, err := readRow(actual)
		fits = errors.Is(err, io.EOF)
	}
	if !fits {
		return &Error{Code: CodeUnsupportedValue, Detail: p.to}
	}
	return nil
}

// checkInputs does the same comparison for tee and split, which write their files themselves.
func (c Client) checkInputs(ctx context.Context, call provider.Call, p plan) error {
	if nested(p.to) {
		return nil
	}
	dir, err := os.MkdirTemp("", "ncly-miller-")
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = os.RemoveAll(dir) }()
	same := p
	same.Verb, same.words = Verb{Name: "cat"}, words{main: p.words.main}
	if p.Verb.Name != "split" || !oneTable(p.to) {
		return c.guarded(ctx, call, same, filepath.Join(dir, "all"))
	}
	// Each file of a split has its own names, so only the records of one file must match.
	same.words.last = []string{"then", "unsparsify"}
	if err := c.guarded(ctx, call, same, filepath.Join(dir, "all")); err != nil {
		return err
	}
	files := filepath.Join(dir, "files")
	if err := os.Mkdir(files, 0o700); err != nil {
		return drift(err.Error())
	}
	if _, err := c.answer(ctx, call, p, []string{"--ojsonl", "--jvquoteall", "--folder", files}); err != nil {
		return err
	}
	entries, err := os.ReadDir(files)
	if err != nil {
		return drift(err.Error())
	}
	for _, e := range entries {
		if err := checkColumns(filepath.Join(files, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func checkColumns(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	dec, table := json.NewDecoder(f), columns{}
	for {
		r, err := readRow(dec)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return drift(err.Error())
		}
		if err := table.fit(&r); err != nil {
			return err
		}
	}
}
