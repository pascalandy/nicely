package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "VisiData loader failed" }

func extension(path, fallback string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "":
		return fallback
	case "ldjson", "ndjson":
		return "jsonl"
	case "db":
		return "sqlite"
	case "markdown":
		return "md"
	}
	return ext
}

func (r *Request) load(ctx context.Context, call provider.Call, manifest []byte) error {
	format := extension(r.Input, "csv")
	if format != "sqlite" && (!utf8.Valid(r.Data) || bytes.HasPrefix(r.Data, []byte("\xef\xbb\xbf")) && format != "rec") {
		return ErrInvalid
	}
	var err error
	switch format {
	case "csv":
		r.Rows, err = csv.NewReader(bytes.NewReader(r.Data)).ReadAll()
	case "json", "jsonl", "jsonla", "tsv", "psv", "usv", "fixed", "toml", "sqlite", "rec", "lsv", "xml", "html":
		if format == "sqlite" && !sqliteFile(r.Data) {
			return ErrInvalid
		}
		dir, err := os.MkdirTemp("", "ncly-sheet-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path := filepath.Join(dir, "sheet."+format)
		if err = os.WriteFile(path, r.Data, 0o600); err != nil {
			return err
		}
		var original [][]string
		if format == "sqlite" {
			original, err = sqliteRows(ctx, call, manifest, path)
			if err != nil {
				return err
			}
		}
		markup := format == "xml" || format == "html"
		if markup {
			if bytes.Contains(r.Data, []byte("<!")) || bytes.Contains(r.Data, []byte("<?")) || bytes.ContainsRune(r.Data, 0) {
				return ErrInvalid
			}
			r.Rows, err = markupRows(ctx, call, manifest, path, format)
		} else {
			r.Rows, err = loadRows(ctx, call, manifest, path, format)
		}
		if err != nil {
			return err
		}
		if format == "lsv" && bytes.HasSuffix(r.Data, []byte("\n\n")) && len(r.Rows) > 1 && strings.Join(r.Rows[len(r.Rows)-1], "") == "" {
			r.Rows = r.Rows[:len(r.Rows)-1]
		}
		if format == "sqlite" && !sameRows(original, r.Rows) || format != "sqlite" && !markup && !matchesSource(format, r.Data, r.Rows) {
			return ErrInvalid
		}
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		if err = w.WriteAll(r.Rows); err != nil {
			return ErrInvalid
		}
		r.Data = buf.Bytes()
	default:
		return ErrInvalid
	}
	if err != nil || len(r.Rows) < 2 || len(r.Rows[0]) == 0 || len(r.Data) > 900000 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, name := range r.Rows[0] {
		if name == "" || seen[name] {
			return ErrInvalid
		}
		seen[name] = true
	}
	for _, row := range r.Rows {
		if len(row) != len(r.Rows[0]) {
			return ErrInvalid
		}
		for _, v := range row {
			if strings.ContainsAny(v, "\t\r\n\x00\x1b") {
				return ErrInvalid
			}
		}
	}
	return nil
}

func loadRows(ctx context.Context, call provider.Call, manifest []byte, path, format string) ([][]string, error) {
	p := program(manifest)
	p.Args = []string{"-N", "--motd-url=", "-b", "-f", format, path}
	if format == "csv" {
		p.Args = append(p.Args, "--csv-skipinitialspace=False")
	}
	if format == "sqlite" || format == "rec" {
		p.Args = append(p.Args, "+:0::")
	}
	p.Args = append(p.Args, "-of", "jsonla", "-o", "-")
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &Failure{*problem}
	}
	if ended.Exit != 0 || len(ended.Stderr) != 0 || !bytes.HasSuffix(ended.Stdout, []byte("\n")) {
		return nil, ErrInvalid
	}
	return arrays(ended.Stdout)
}

func arrays(data []byte) ([][]string, error) {
	var rows [][]string
	for line := range bytes.Lines(data) {
		var values []any
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.UseNumber()
		if !json.Valid(line) || dec.Decode(&values) != nil || len(values) == 0 {
			return nil, ErrInvalid
		}
		var row []string
		for _, v := range values {
			switch v.(type) {
			case string, json.Number, bool:
				row = append(row, fmt.Sprint(v))
			default:
				return nil, ErrInvalid
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func matchesSource(format string, data []byte, rows [][]string) bool {
	if len(rows) < 2 {
		return false
	}
	switch format {
	case "fixed":
		return matchesFixed(data, rows)
	case "rec", "lsv":
		return matchesRecords(format, data, rows)
	case "toml":
		return matchesTOML(data, rows)
	case "tsv", "psv", "usv":
		sep, end := "\t", "\n"
		if format == "psv" {
			sep = "|"
		}
		if format == "usv" {
			sep, end = "␟", "␞"
		}
		var b strings.Builder
		for _, row := range rows {
			b.WriteString(strings.Join(row, sep) + end)
		}
		return strings.TrimSuffix(b.String(), end) == strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), end)
	case "json", "jsonl":
		return objects(data, rows, format == "jsonl")
	case "jsonla":
		original, err := arrays(data)
		return err == nil && sameRows(original, rows)
	}
	return false
}
