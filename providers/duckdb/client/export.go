package client

import (
	"bufio"
	"context"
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
}

// Export writes the rows of one statement. A first JSON pass proves that the text gives one result set with distinct names.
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
	inputs := e.Files
	if e.DB != Memory {
		inputs = append([]string{e.DB}, e.Files...)
	}
	res.Written, err = c.publish(e.Target, inputs, func(dir, file string) error {
		s := session{db: opened, input: e.DB, files: e.Files, stage: filepath.Join(dir, "rows"), guarded: []string{"-c", e.SQL}}
		if _, err := c.run(ctx, call, s); err != nil {
			return err
		}
		if res.Count, err = countRows(s.stage, e.Format == "json" || e.Format == "jsonlines"); err != nil {
			return err
		}
		if res.Count == 0 {
			return fail(CodeNoResult, "no_result", e.Output)
		}
		if e.Format == "json" {
			return os.Rename(s.stage, file)
		}
		if e.Format == "parquet" {
			return c.parquet(ctx, call, s, e.SQL, file, res.Count)
		}
		s.stage = file
		s.setup = []string{".mode " + e.Format, dot(".nullvalue", e.Null)}
		if e.NoHeader {
			s.setup = append(s.setup, ".headers off")
		}
		if _, err := c.run(ctx, call, s); err != nil {
			return err
		}
		return checkLines(file, e, res.Count)
	})
	return res, err
}

// parquet writes the rows with COPY, because no output mode of the shell writes this format. Then it reads them again.
func (c Client) parquet(ctx context.Context, call provider.Call, s session, sql, file string, want int) error {
	sql = strings.TrimRight(strings.TrimSpace(sql), "; \t\r\n")
	s.stage, s.files = "", append([]string{file}, s.files...)
	s.guarded = []string{"-c", "COPY (\n" + sql + "\n) TO " + text(file) + " (FORMAT parquet, USE_TMP_FILE false)"}
	if _, err := c.run(ctx, call, s); err != nil {
		return err
	}
	var got []struct{ N int }
	err := c.objects(ctx, call, Memory, s.input, "SELECT count(*) AS N FROM read_parquet("+text(file)+")", &got)
	if err != nil || len(got) != 1 || got[0].N != want {
		return errors.Join(errShape, err)
	}
	return nil
}

// countRows reads the JSON pass. A JSON file cannot hold NaN or Infinity, so strict refuses them.
func countRows(path string, strict bool) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	r := newPlain(f)
	count, err := decode(r, func([]string, map[string]any) {})
	if err == nil && strict && r.found {
		return 0, invalid("nan", "a value is NaN or infinite, which JSON cannot hold")
	}
	return count, err
}

// checkLines reads the whole file again, and refuses a file that is cut or holds too few rows.
// A line break in a value makes more lines than rows, so only the CSV count is exact.
func checkLines(path string, e Export, want int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	got, quoted, last, r := 0, false, byte('\n'), bufio.NewReader(f)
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
		last = b
	}
	switch {
	case e.NoHeader || e.Format == "jsonlines":
	case e.Format == "markdown":
		want += 2
	default:
		want++
	}
	if quoted || last != '\n' || got < want || e.Format == "csv" && got != want {
		return errShape
	}
	return nil
}
