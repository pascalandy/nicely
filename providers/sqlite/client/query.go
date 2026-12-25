package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Rows is the one result set of a query.
type Rows struct {
	Columns []string         `json:"columns"`
	Rows    []map[string]any `json:"rows"`
	Count   int              `json:"row_count"`
}

// Param binds one named parameter, such as :name, to a value.
type Param struct{ Name, Value string }

var (
	paramName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	jsonNumber = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)
)

// Params reads the name=value pairs of the caller.
func Params(pairs []string) ([]Param, error) {
	var params []Param
	for _, pair := range pairs {
		name, value, found := strings.Cut(pair, "=")
		if !found || !paramName.MatchString(name) || strings.ContainsRune(value, 0) {
			return nil, invalid("param", "bad parameter %q", pair)
		}
		params = append(params, Param{name, value})
	}
	return params, nil
}

// bound gives the steps that bind each parameter, then the SQL. A JSON number binds as a number, and the rest as text.
func bound(sql string, params []Param, before ...step) []step {
	steps := before
	for _, p := range params {
		value := p.Value
		if !jsonNumber.MatchString(value) {
			value = text(value)
		}
		steps = append(steps, dot(".parameter set", ":"+p.Name, value))
	}
	return append(steps, user(sql))
}

// Query reads the rows of one statement. The database opens read-only, in safe mode.
func (c Client) Query(ctx context.Context, call provider.Call, db, sql string, params []Param) (Rows, error) {
	sql, err := oneStatement(sql)
	if err != nil {
		return Rows{}, err
	}
	if err := checkFile(db); err != nil {
		return Rows{}, err
	}
	s := session{db: local(db), input: db, json: true, steps: bound(sql, params)}
	out, err := c.run(ctx, call, s)
	if err != nil {
		return Rows{}, err
	}
	res, texts, err := readRows(out)
	if err != nil || !texts || setting(sql) {
		return res, err
	}
	rows := newRowTable(len(res.Columns))
	s.steps = append(bound(rows.store("TEMP TABLE", sql), params), own(rows.cut()), own(rows.stored(res.Columns)))
	if out, err = c.run(ctx, call, s); err != nil {
		return Rows{}, err
	}
	count, out, _ := strings.Cut(out, "\n")
	if count != `[{"n":0}]` {
		return Rows{}, cutText()
	}
	again, _, err := readRows(out)
	again.Columns = res.Columns
	return again, err
}

// readRows reads one JSON result, and reports whether a value is a text or a BLOB.
func readRows(out string) (res Rows, texts bool, err error) {
	res = Rows{Columns: []string{}, Rows: []map[string]any{}}
	res.Count, err = decode(strings.NewReader(out), func(columns []string, row map[string]any) {
		res.Columns, res.Rows = columns, append(res.Rows, row)
		for _, value := range row {
			_, text := value.(string)
			texts = texts || text
		}
	})
	if err != nil {
		return Rows{}, false, err
	}
	return res, texts, nil
}

// decode reads one JSON array of flat objects, and counts them. A second array means a second statement.
func decode(r io.Reader, each func(columns []string, row map[string]any)) (int, error) {
	d, count := json.NewDecoder(r), 0
	d.UseNumber()
	if t, err := d.Token(); errors.Is(err, io.EOF) {
		return 0, nil
	} else if err != nil || t != json.Delim('[') {
		return 0, invalid("sql", "the statement gives no plain result set")
	}
	for d.More() {
		columns, row, err := decodeRow(d)
		if err != nil {
			return 0, err
		}
		each(columns, row)
		count++
	}
	if _, err := d.Token(); err != nil {
		return 0, errors.Join(errShape, err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return 0, invalid("sql", "the text holds more than one statement")
	}
	return count, nil
}

func decodeRow(d *json.Decoder) ([]string, map[string]any, error) {
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, errors.Join(errShape, err)
	}
	var columns []string
	row := map[string]any{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok {
			return nil, nil, errors.Join(errShape, err)
		}
		if _, twice := row[name]; twice {
			return nil, nil, invalid("columns", "two columns have the name %q", name)
		}
		value, err := d.Token()
		if _, nested := value.(json.Delim); err != nil || nested {
			return nil, nil, errors.Join(errShape, err)
		}
		columns, row[name] = append(columns, name), finite(value)
	}
	_, err := d.Token()
	return columns, row, err
}

// finite turns an infinite value into text, because sqlite3 writes it as a number that no JSON reader can hold.
func finite(value any) any {
	n, ok := value.(json.Number)
	if !ok {
		return value
	}
	switch f, _ := n.Float64(); {
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return value
}

// Export describes one export of rows to a file.
type Export struct {
	Target
	DB, SQL, Format string
	NoHeader        bool
	Params          []Param
}

// Exported describes the exported file.
type Exported struct {
	Written
	Count    int    `json:"row_count"`
	Format   string `json:"format"`
	NoHeader bool   `json:"no_header"`
}

// Export writes the rows of one statement. A first JSON pass proves that the text gives one result set, and names its columns.
func (c Client) Export(ctx context.Context, call provider.Call, e Export) (Exported, error) {
	res := Exported{Format: e.Format, NoHeader: e.NoHeader}
	sql, err := oneStatement(e.SQL)
	if err != nil {
		return res, err
	}
	if e.NoHeader && e.Format != "csv" && e.Format != "tabs" {
		return res, invalid("header", "--no-header needs the csv or tabs format")
	}
	if err := checkFile(e.DB); err != nil {
		return res, err
	}
	res.Written, err = c.publish(e.Target, []string{e.DB}, func(dir, file string) error {
		// Every pass reads one copy, so another writer cannot change the rows between them.
		copied, rows := filepath.Join(dir, "copy.db"), filepath.Join(dir, "rows")
		if err := c.snapshot(ctx, call, e.DB, copied); err != nil {
			return ownFailure(err)
		}
		if _, err := c.run(ctx, call, session{db: copied, input: e.DB, json: true, stage: rows, steps: bound(sql, e.Params)}); err != nil {
			return err
		}
		var columns []string
		count, err := countRows(rows, func(names []string, _ map[string]any) { columns = names })
		if err != nil {
			return err
		}
		if count > 0 && !setting(sql) {
			table := newRowTable(len(columns))
			if count, err = c.storeRows(ctx, call, copied, e, sql, table); err != nil {
				return err
			}
			sql, e.Params = table.stored(columns), nil
		}
		if res.Count = count; count == 0 {
			return fail(CodeNoResult, "no_result", e.Output)
		}
		title := "on"
		if e.NoHeader {
			title = "off"
		}
		mode := own(".mode " + e.Format + " --title " + title + " --limits off --escape off")
		if e.Format == "json" {
			mode = own(".mode json --limits off")
		}
		_, err = c.run(ctx, call, session{db: copied, input: e.DB, stage: file, steps: bound(sql, e.Params, mode)})
		if err != nil {
			return err
		}
		return checkExport(file, e, count)
	})
	return res, err
}

// storeRows saves the rows in the private copy, and counts them.
func (c Client) storeRows(ctx context.Context, call provider.Call, copied string, e Export, sql string, table rowTable) (int, error) {
	steps := bound(table.store("TABLE", sql), e.Params)
	result := "CASE WHEN (" + table.cut() + ") > 0 THEN -1 ELSE (SELECT count(*) FROM \"" + table.name + "\") END"
	out, err := c.run(ctx, call, session{db: copied, input: e.DB, write: true, steps: valued(steps, result)})
	if err != nil {
		return 0, err
	}
	count, err := value(out)
	if err == nil && count < 0 {
		err = cutText()
	}
	return int(count), err
}
