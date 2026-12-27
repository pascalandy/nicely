package client

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Export describes one export of rows to a file.
type Export struct {
	Target
	DB, SQL, Format string
	Files           []string
	NoHeader        bool
	Null            string
}

// Exported describes the exported file.
type Exported struct {
	Written
	Count    int    `json:"row_count"`
	Format   string `json:"format"`
	NoHeader bool   `json:"no_header"`
	Skips    []Skip `json:"-"`
}

// Export runs one statement once, and keeps its rows in a private database. Each file and each count comes from these rows,
// because a second run of random() or of a sample gives other rows.
func (c Client) Export(ctx context.Context, call provider.Call, e Export) (Exported, error) {
	res := Exported{Format: e.Format, NoHeader: e.NoHeader}
	if err := checkSQL(e.SQL); err != nil {
		return res, err
	}
	table := e.Format == "csv" || e.Format == "tabs"
	if e.NoHeader && !table {
		return res, invalid("header", "--no-header needs the csv or tabs format")
	}
	if e.Null != "" && !table && e.Format != "markdown" && e.Format != "html" {
		return res, invalid("null", "--null needs a text format")
	}
	opened, err := source(e.DB, e.Files)
	if err != nil {
		return res, err
	}
	csv, err := c.guard(ctx, call, e.SQL, opened, e.DB, e.Files)
	if err != nil {
		return res, err
	}
	inputs := e.Files
	if e.DB != Memory {
		inputs = append([]string{e.DB}, e.Files...)
	}
	res.Written, err = c.publish(e.Target, inputs, func(dir, file string) error {
		held, err := c.hold(ctx, call, e, opened, dir)
		if err != nil {
			return err
		}
		s := session{db: held, input: e.DB, stage: filepath.Join(dir, "rows"), setup: []string{heldRows}}
		if _, err := c.run(ctx, call, s); err != nil {
			return ownFailure(err)
		}
		var columns int
		if res.Count, columns, err = countRows(s.stage, e.Format == "json" || e.Format == "jsonlines"); err != nil {
			return err
		}
		if res.Count == 0 {
			return fail(CodeNoResult, "no_result", e.Output)
		}
		if e.Format == "json" {
			// stagedreplace: Both files belong to the private FileOutput producer.
			return os.Rename(s.stage, file)
		}
		if e.Format == "parquet" {
			return c.parquet(ctx, call, s, file, res.Count)
		}
		s.stage = file
		s.setup = []string{".mode " + e.Format, dot(".nullvalue", e.Null)}
		if e.NoHeader {
			s.setup = append(s.setup, ".headers off")
		}
		s.setup = append(s.setup, heldRows)
		if _, err := c.run(ctx, call, s); err != nil {
			return ownFailure(err)
		}
		return checkLines(file, e, res.Count, columns)
	})
	if err == nil {
		res.Skips, err = c.skips(ctx, call, csv, e.Files)
	}
	return res, err
}

const (
	heldTable = `"ncly rows"`
	heldRows  = "SELECT * FROM " + heldTable
)

// hold runs the statement in safe mode, and stores its rows in a new private database. The database of the caller is attached read-only.
func (c Client) hold(ctx context.Context, call provider.Call, e Export, opened, dir string) (string, error) {
	name := "ncly-" + rand.Text()
	held := filepath.Join(dir, name+".db")
	s := session{db: held, input: e.DB, files: e.Files, write: true}
	if opened != Memory {
		// duckdb names a database after its file, with exceptions such as temp.db. SQL of the caller can use that name.
		var own []struct{ S string }
		if err := c.objects(ctx, call, opened, e.DB, `SELECT current_database() AS "S"`, &own); err != nil {
			return "", err
		}
		if len(own) != 1 {
			return "", errShape
		}
		s.setup = []string{"ATTACH " + text(opened) + " AS " + named(own[0].S) + " (READ_ONLY)", "USE " + named(own[0].S)}
	}
	sql := strings.TrimRight(strings.TrimSpace(e.SQL), "; \t\r\n")
	s.guarded = []string{"-c", "CREATE TABLE " + named(name) + ".main." + heldTable + " AS (\n" + sql + "\n)"}
	_, err := c.run(ctx, call, s)
	return held, err
}

// parquet writes the rows with COPY, because no output mode of the shell writes this format. Then it reads them again.
func (c Client) parquet(ctx context.Context, call provider.Call, s session, file string, want int) error {
	s.stage, s.setup = "", []string{"COPY " + heldTable + " TO " + text(file) + " (FORMAT parquet, USE_TMP_FILE false)"}
	if _, err := c.run(ctx, call, s); err != nil {
		return ownFailure(err)
	}
	var got []struct{ N int }
	err := c.objects(ctx, call, Memory, s.input, "SELECT count(*) AS N FROM read_parquet("+text(file)+")", &got)
	if err != nil || len(got) != 1 || got[0].N != want {
		return errors.Join(errShape, err)
	}
	return nil
}

// countRows reads the JSON pass. A JSON file cannot hold NaN or Infinity, so strict refuses them.
func countRows(path string, strict bool) (count, columns int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	r := newPlain(f)
	count, err = decode(r, func(names []string, _ map[string]any) { columns = len(names) })
	if err == nil && strict && r.found {
		return 0, 0, invalid("nan", "a value is NaN or infinite, which JSON cannot hold")
	}
	return count, columns, err
}

// checkLines reads the whole file again, and refuses a file that is cut or holds too few rows.
// The formats tabs and markdown have no way to write a line break in a value, and tabs none for a tab.
func checkLines(path string, e Export, want, columns int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	switch e.Format {
	case "jsonlines":
		return jsonLines(f, want)
	case "html":
		return htmlRows(f, want+1)
	}
	got, tabs, quoted, last, r := 0, 0, false, byte('\n'), bufio.NewReader(f)
	for {
		b, err := r.ReadByte()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if b == '"' && e.Format == "csv" {
			quoted = !quoted
		}
		if b == '\n' && !quoted {
			got++
		}
		if b == '\t' {
			tabs++
		}
		last = b
	}
	switch {
	case e.NoHeader:
	case e.Format == "markdown":
		want += 2
	default:
		want++
	}
	if got > want && (e.Format == "tabs" || e.Format == "markdown") || e.Format == "tabs" && tabs > got*(columns-1) {
		return invalid("table", "a value holds a tab or a line break, which %s cannot hold", e.Format)
	}
	if quoted || last != '\n' || got < want || e.Format == "csv" && got != want {
		return errShape
	}
	return nil
}

func jsonLines(r io.Reader, want int) error {
	got, last, lines := 0, false, bufio.NewReader(r)
	for !last {
		line, err := lines.ReadBytes('\n')
		if last = errors.Is(err, io.EOF); err != nil && !last || last && len(line) > 0 {
			return errors.Join(errShape, err)
		}
		if !last && !json.Valid(line) {
			return errShape
		}
		got++
	}
	if got-1 != want {
		return errShape
	}
	return nil
}

// htmlRows counts the rows that end. duckdb escapes each < of a value, so only its own tags match.
func htmlRows(r io.Reader, want int) error {
	raw, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if bytes.Count(raw, []byte("<tr>")) != want || bytes.Count(raw, []byte("</tr>\n")) != want || !bytes.HasSuffix(raw, []byte("</tr>\n")) {
		return errShape
	}
	return nil
}
